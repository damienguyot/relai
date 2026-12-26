#if !defined(_WIN32_WINNT) || _WIN32_WINNT < 0x0A00
#undef _WIN32_WINNT
#define _WIN32_WINNT 0x0A00
#endif

#include "relai_video.h"

#include <windows.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include <libavutil/time.h>

#include "capture_dxgi.h"
#include "encoder_nvenc.h"

#define RV_SLOTS 6
#define RV_ENC_QUEUE 4
#define RV_PKT_SLOTS 64

typedef struct {
    uint8_t* data;
    int refs;
    uint64_t seq;
} rv_slot;

typedef struct {
    int slot;
    uint64_t seq;
} rv_enc_item;

typedef struct {
    uint8_t* data;
    int size;
    int64_t pts;
    int key;
} rv_pkt;

struct rv_handle {
    rv_config cfg;
    CRITICAL_SECTION lock;
    CONDITION_VARIABLE enc_cond;
    CONDITION_VARIABLE pkt_cond;
    HANDLE stop_event;

    dxgi_capture capture;
    int capture_ok;
    int capture_w;
    int capture_h;
    int out_w;
    int out_h;
    int stride;

    rv_slot slots[RV_SLOTS];
    int latest_slot;
    uint64_t latest_seq;

    rv_enc_item enc_queue[RV_ENC_QUEUE];
    int enc_head;
    int enc_count;

    rv_pkt pkts[RV_PKT_SLOTS];
    int pkt_head;
    int pkt_count;

    nvenc_encoder enc;
    int enc_ok;

    HANDLE capture_thread;
    HANDLE sched_thread;
    HANDLE enc_thread;
    HANDLE wait_timer;

    int running;
    volatile int stop;
    int closed;

    uint64_t captured;
    uint64_t encoded;
    uint64_t dropped;
    uint64_t buffer_not_writable;
    uint64_t capture_skipped;
    char error[256];
};

static void release_slot_locked(rv_handle* h, int slot)
{
    if (slot < 0 || slot >= RV_SLOTS)
        return;
    if (h->slots[slot].refs > 0)
        h->slots[slot].refs--;
}

static int packet_cb(const uint8_t* data, int size, int64_t pts, int key, void* opaque)
{
    rv_handle* h = (rv_handle*)opaque;
    uint8_t* copy;

    if (!h || !data || size <= 0)
        return 0;
    copy = (uint8_t*)malloc((size_t)size);
    if (!copy)
        return -1;
    memcpy(copy, data, (size_t)size);

    EnterCriticalSection(&h->lock);
    if (h->pkt_count >= RV_PKT_SLOTS) {
        rv_pkt* old = &h->pkts[h->pkt_head];
        free(old->data);
        old->data = NULL;
        h->pkt_head = (h->pkt_head + 1) % RV_PKT_SLOTS;
        h->pkt_count--;
        h->dropped++;
    }
    {
        int idx = (h->pkt_head + h->pkt_count) % RV_PKT_SLOTS;
        h->pkts[idx].data = copy;
        h->pkts[idx].size = size;
        h->pkts[idx].pts = pts;
        h->pkts[idx].key = key;
        h->pkt_count++;
        h->encoded++;
    }
    WakeConditionVariable(&h->pkt_cond);
    LeaveCriticalSection(&h->lock);
    return 0;
}

static DWORD WINAPI capture_thread_proc(LPVOID opaque)
{
    rv_handle* h = (rv_handle*)opaque;

    while (!h->stop) {
        int slot = -1;
        int i, got_new = 0, ret;

        EnterCriticalSection(&h->lock);
        for (i = 0; i < RV_SLOTS; i++) {
            if (h->slots[i].refs == 0) {
                slot = i;
                h->slots[i].refs = 1;
                break;
            }
        }
        if (slot < 0) {
            h->capture_skipped++;
            LeaveCriticalSection(&h->lock);
            WaitForSingleObject(h->stop_event, 2);
            continue;
        }
        LeaveCriticalSection(&h->lock);

        ret = dxgi_capture_frame(&h->capture, h->slots[slot].data, h->stride, &got_new);
        if (ret < 0) {
            EnterCriticalSection(&h->lock);
            h->slots[slot].refs = 0;
            if (!h->error[0])
                snprintf(h->error, sizeof(h->error), "%s", h->capture.error);
            h->stop = 1;
            h->closed = 1;
            WakeConditionVariable(&h->enc_cond);
            WakeConditionVariable(&h->pkt_cond);
            LeaveCriticalSection(&h->lock);
            SetEvent(h->stop_event);
            break;
        }
        if (!got_new) {
            EnterCriticalSection(&h->lock);
            h->slots[slot].refs = 0;
            LeaveCriticalSection(&h->lock);
            WaitForSingleObject(h->stop_event, 2);
            continue;
        }
        EnterCriticalSection(&h->lock);
        if (h->latest_slot >= 0)
            release_slot_locked(h, h->latest_slot);
        h->latest_seq++;
        h->slots[slot].seq = h->latest_seq;
        h->latest_slot = slot;
        LeaveCriticalSection(&h->lock);
    }
    return 0;
}

static void wait_until(rv_handle* h, int64_t target_us)
{
    int64_t now = av_gettime_relative();
    int64_t delay = target_us - now;
    if (delay <= 0)
        return;
    if (h->wait_timer) {
        LARGE_INTEGER due;
        due.QuadPart = -(LONGLONG)delay * 10;
        if (SetWaitableTimer((HANDLE)h->wait_timer, &due, 0, NULL, NULL, FALSE)) {
            WaitForSingleObject((HANDLE)h->wait_timer, INFINITE);
            return;
        }
    }
    Sleep((DWORD)((delay + 999) / 1000));
}

static DWORD WINAPI scheduler_thread_proc(LPVOID opaque)
{
    rv_handle* h = (rv_handle*)opaque;
    int64_t period_us = 1000000 / (h->cfg.fps > 0 ? h->cfg.fps : 60);
    int64_t next = av_gettime_relative();

    while (!h->stop) {
        int64_t now;
        wait_until(h, next);
        if (h->stop)
            break;
        now = av_gettime_relative();
        if (now - next > period_us)
            next = now;
        else
            next += period_us;

        EnterCriticalSection(&h->lock);
        if (h->latest_slot >= 0) {
            int slot = h->latest_slot;
            uint64_t seq = h->latest_seq;
            h->slots[slot].refs++;
            h->captured++;
            if (h->enc_count >= RV_ENC_QUEUE) {
                int old = h->enc_queue[h->enc_head].slot;
                release_slot_locked(h, old);
                h->enc_head = (h->enc_head + 1) % RV_ENC_QUEUE;
                h->enc_count--;
                h->dropped++;
                h->buffer_not_writable++;
            }
            {
                int idx = (h->enc_head + h->enc_count) % RV_ENC_QUEUE;
                h->enc_queue[idx].slot = slot;
                h->enc_queue[idx].seq = seq;
                h->enc_count++;
            }
            WakeConditionVariable(&h->enc_cond);
        }
        LeaveCriticalSection(&h->lock);
    }
    return 0;
}

static DWORD WINAPI encoder_thread_proc(LPVOID opaque)
{
    rv_handle* h = (rv_handle*)opaque;

    for (;;) {
        rv_enc_item item;
        int ret;

        EnterCriticalSection(&h->lock);
        while (h->enc_count == 0 && !h->stop)
            SleepConditionVariableCS(&h->enc_cond, &h->lock, INFINITE);
        if (h->stop || h->enc_count == 0) {
            LeaveCriticalSection(&h->lock);
            break;
        }
        item = h->enc_queue[h->enc_head];
        h->enc_head = (h->enc_head + 1) % RV_ENC_QUEUE;
        h->enc_count--;
        LeaveCriticalSection(&h->lock);

        ret = nvenc_encode_frame(&h->enc, h->slots[item.slot].data, h->stride, packet_cb, h);
        if (ret == 1) {
            EnterCriticalSection(&h->lock);
            h->dropped++;
            h->buffer_not_writable++;
            LeaveCriticalSection(&h->lock);
        } else if (ret < 0) {
            EnterCriticalSection(&h->lock);
            if (!h->error[0])
                snprintf(h->error, sizeof(h->error), "%s", h->enc.error);
            h->stop = 1;
            h->closed = 1;
            WakeConditionVariable(&h->enc_cond);
            WakeConditionVariable(&h->pkt_cond);
            LeaveCriticalSection(&h->lock);
            SetEvent(h->stop_event);
        }
        EnterCriticalSection(&h->lock);
        release_slot_locked(h, item.slot);
        LeaveCriticalSection(&h->lock);
    }
    nvenc_flush(&h->enc, packet_cb, h);
    return 0;
}

rv_handle* rv_create(const rv_config* cfg)
{
    rv_handle* h;
    int i;

    if (!cfg)
        return NULL;
    h = (rv_handle*)calloc(1, sizeof(*h));
    if (!h)
        return NULL;
    h->cfg = *cfg;
    h->latest_slot = -1;
    InitializeCriticalSection(&h->lock);
    InitializeConditionVariable(&h->enc_cond);
    InitializeConditionVariable(&h->pkt_cond);
    h->stop_event = CreateEventW(NULL, TRUE, FALSE, NULL);
    if (!h->stop_event) {
        free(h);
        return NULL;
    }
    h->capture_ok = dxgi_capture_init(&h->capture, cfg->output_idx, cfg->draw_mouse, cfg->debug) == 0;
    if (h->capture_ok) {
        h->capture_w = h->capture.width;
        h->capture_h = h->capture.height;
        h->stride = h->capture_w * 4;
        for (i = 0; i < RV_SLOTS; i++) {
            h->slots[i].data = (uint8_t*)malloc((size_t)h->stride * h->capture_h);
            if (!h->slots[i].data) {
                h->capture_ok = 0;
                snprintf(h->error, sizeof(h->error), "allocation buffers capture");
                break;
            }
        }
    } else {
        snprintf(h->error, sizeof(h->error), "%s", h->capture.error);
    }
    return h;
}

int rv_start(rv_handle* h)
{
    int fps;
    int dst_w, dst_h;

    if (!h)
        return -1;
    if (h->running)
        return 0;
    if (!h->capture_ok) {
        if (!h->error[0])
            snprintf(h->error, sizeof(h->error), "capture DXGI indisponible");
        return -1;
    }
    fps = h->cfg.fps > 0 ? h->cfg.fps : 60;
    dst_w = h->cfg.target_width > 0 ? h->cfg.target_width : h->capture_w;
    dst_h = h->cfg.target_height > 0 ? h->cfg.target_height : h->capture_h;
    h->out_w = dst_w;
    h->out_h = dst_h;
    if (nvenc_init(&h->enc, h->capture_w, h->capture_h, dst_w, dst_h, fps, h->cfg.bitrate) < 0) {
        snprintf(h->error, sizeof(h->error), "%s", h->enc.error);
        return -1;
    }
    h->enc_ok = 1;
    h->wait_timer = CreateWaitableTimerExW(NULL, NULL, CREATE_WAITABLE_TIMER_HIGH_RESOLUTION, TIMER_ALL_ACCESS);
    ResetEvent(h->stop_event);
    h->stop = 0;
    h->closed = 0;
    h->latest_slot = -1;
    h->latest_seq = 0;
    h->enc_head = 0;
    h->enc_count = 0;
    h->pkt_head = 0;
    h->pkt_count = 0;
    h->captured = h->encoded = h->dropped = h->buffer_not_writable = h->capture_skipped = 0;
    h->running = 1;
    h->enc_thread = CreateThread(NULL, 0, encoder_thread_proc, h, 0, NULL);
    h->sched_thread = CreateThread(NULL, 0, scheduler_thread_proc, h, 0, NULL);
    h->capture_thread = CreateThread(NULL, 0, capture_thread_proc, h, 0, NULL);
    if (!h->enc_thread || !h->sched_thread || !h->capture_thread) {
        snprintf(h->error, sizeof(h->error), "CreateThread");
        rv_stop(h);
        return -1;
    }
    return 0;
}

void rv_stop(rv_handle* h)
{
    int i;

    if (!h || !h->running)
        return;
    h->stop = 1;
    SetEvent(h->stop_event);
    EnterCriticalSection(&h->lock);
    WakeConditionVariable(&h->enc_cond);
    WakeConditionVariable(&h->pkt_cond);
    LeaveCriticalSection(&h->lock);
    if (h->sched_thread) {
        WaitForSingleObject(h->sched_thread, INFINITE);
        CloseHandle(h->sched_thread);
        h->sched_thread = NULL;
    }
    if (h->capture_thread) {
        WaitForSingleObject(h->capture_thread, INFINITE);
        CloseHandle(h->capture_thread);
        h->capture_thread = NULL;
    }
    if (h->enc_thread) {
        WaitForSingleObject(h->enc_thread, INFINITE);
        CloseHandle(h->enc_thread);
        h->enc_thread = NULL;
    }
    EnterCriticalSection(&h->lock);
    for (i = 0; i < RV_ENC_QUEUE; i++)
        release_slot_locked(h, h->enc_queue[i].slot);
    h->enc_count = 0;
    h->enc_head = 0;
    h->closed = 1;
    WakeConditionVariable(&h->pkt_cond);
    LeaveCriticalSection(&h->lock);
    h->running = 0;
}

void rv_destroy(rv_handle* h)
{
    int i;
    if (!h)
        return;
    rv_stop(h);
    dxgi_capture_uninit(&h->capture);
    if (h->enc_ok)
        nvenc_uninit(&h->enc);
    for (i = 0; i < RV_SLOTS; i++)
        free(h->slots[i].data);
    for (i = 0; i < RV_PKT_SLOTS; i++)
        free(h->pkts[i].data);
    if (h->wait_timer)
        CloseHandle(h->wait_timer);
    if (h->stop_event)
        CloseHandle(h->stop_event);
    DeleteCriticalSection(&h->lock);
    free(h);
}

int rv_read_frame(rv_handle* h, uint8_t* out, int cap, int timeout_ms)
{
    DWORD deadline = GetTickCount64() + (timeout_ms > 0 ? (DWORD)timeout_ms : 0);

    if (!h || !out || cap <= 0)
        return -1;
    EnterCriticalSection(&h->lock);
    while (h->pkt_count == 0 && !h->closed) {
        DWORD now = GetTickCount64();
        DWORD remaining;
        if (timeout_ms <= 0)
            break;
        if (now >= deadline)
            break;
        remaining = deadline - now;
        SleepConditionVariableCS(&h->pkt_cond, &h->lock, remaining);
    }
    if (h->pkt_count == 0) {
        int closed = h->closed;
        LeaveCriticalSection(&h->lock);
        return closed ? -1 : 0;
    }
    {
        rv_pkt p = h->pkts[h->pkt_head];
        h->pkts[h->pkt_head].data = NULL;
        h->pkt_head = (h->pkt_head + 1) % RV_PKT_SLOTS;
        h->pkt_count--;
        if (p.size > cap) {
            free(p.data);
            LeaveCriticalSection(&h->lock);
            return -2;
        }
        memcpy(out, p.data, (size_t)p.size);
        free(p.data);
        LeaveCriticalSection(&h->lock);
        return p.size;
    }
}

void rv_get_stats(rv_handle* h, rv_stats* out)
{
    if (!h || !out)
        return;
    EnterCriticalSection(&h->lock);
    out->captured = h->captured;
    out->encoded = h->encoded;
    out->dropped = h->dropped;
    out->buffer_not_writable = h->buffer_not_writable;
    out->capture_skipped = h->capture_skipped;
    out->width = h->capture_w;
    out->height = h->capture_h;
    out->fps = h->cfg.fps;
    LeaveCriticalSection(&h->lock);
}

int rv_get_capture_size(rv_handle* h, int* width, int* height)
{
    if (!h || !h->capture_ok)
        return -1;
    if (width)
        *width = h->capture_w;
    if (height)
        *height = h->capture_h;
    return 0;
}

int rv_last_error(rv_handle* h, char* out, int cap)
{
    if (!h || !out || cap <= 0)
        return -1;
    EnterCriticalSection(&h->lock);
    snprintf(out, (size_t)cap, "%s", h->error);
    LeaveCriticalSection(&h->lock);
    return 0;
}
