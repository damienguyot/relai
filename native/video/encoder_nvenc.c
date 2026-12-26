#include "encoder_nvenc.h"

#include <stdio.h>
#include <string.h>

#include <libavutil/opt.h>
#include <libavutil/pixfmt.h>

static int set_opt(nvenc_encoder* e, const char* name, const char* value)
{
    int ret = av_opt_set(e->ctx->priv_data, name, value, 0);
    if (ret < 0) {
        snprintf(e->error, sizeof(e->error), "av_opt_set %s=%s: %d", name, value, ret);
        return -1;
    }
    return 0;
}

static int setup_encoder(nvenc_encoder* e, int bitrate)
{
    const AVCodec* codec = avcodec_find_encoder_by_name("av1_nvenc");
    int ret;

    if (!codec) {
        snprintf(e->error, sizeof(e->error), "av1_nvenc introuvable");
        return -1;
    }
    e->ctx = avcodec_alloc_context3(codec);
    if (!e->ctx) {
        snprintf(e->error, sizeof(e->error), "avcodec_alloc_context3");
        return -1;
    }
    ret = av_hwdevice_ctx_create(&e->hw_device_ctx, AV_HWDEVICE_TYPE_CUDA, NULL, NULL, 0);
    if (ret < 0) {
        snprintf(e->error, sizeof(e->error), "av_hwdevice_ctx_create cuda: %d", ret);
        return -1;
    }
    e->hw_frames_ctx = av_hwframe_ctx_alloc(e->hw_device_ctx);
    if (!e->hw_frames_ctx) {
        snprintf(e->error, sizeof(e->error), "av_hwframe_ctx_alloc");
        return -1;
    }
    {
        AVHWFramesContext* frames = (AVHWFramesContext*)e->hw_frames_ctx->data;
        frames->format = AV_PIX_FMT_CUDA;
        frames->sw_format = AV_PIX_FMT_NV12;
        frames->width = e->dst_w;
        frames->height = e->dst_h;
        frames->initial_pool_size = 4;
        ret = av_hwframe_ctx_init(e->hw_frames_ctx);
        if (ret < 0) {
            snprintf(e->error, sizeof(e->error), "av_hwframe_ctx_init cuda: %d", ret);
            return -1;
        }
    }

    e->ctx->width = e->dst_w;
    e->ctx->height = e->dst_h;
    e->ctx->time_base = (AVRational){ 1, e->fps };
    e->ctx->framerate = (AVRational){ e->fps, 1 };
    e->ctx->pix_fmt = AV_PIX_FMT_CUDA;
    e->ctx->hw_frames_ctx = av_buffer_ref(e->hw_frames_ctx);
    e->ctx->bit_rate = bitrate;
    e->ctx->rc_max_rate = bitrate;
    e->ctx->rc_min_rate = bitrate;
    e->ctx->gop_size = e->fps;
    e->ctx->max_b_frames = 0;
    if (!e->ctx->hw_frames_ctx) {
        snprintf(e->error, sizeof(e->error), "av_buffer_ref hw_frames_ctx");
        return -1;
    }

    /* Options exactes relevees dans les logs TS6 pour av1_nvenc. */
    if (set_opt(e, "preset", "p6") < 0 ||
        set_opt(e, "tune", "ll") < 0 ||
        set_opt(e, "rc", "cbr") < 0 ||
        set_opt(e, "zerolatency", "1") < 0 ||
        set_opt(e, "delay", "0") < 0 ||
        set_opt(e, "forced-idr", "1") < 0 ||
        set_opt(e, "multipass", "qres") < 0 ||
        set_opt(e, "spatial-aq", "1") < 0 ||
        set_opt(e, "temporal-aq", "1") < 0 ||
        set_opt(e, "aq-strength", "9") < 0 ||
        set_opt(e, "lookahead_level", "0") < 0)
        return -1;

    ret = avcodec_open2(e->ctx, codec, NULL);
    if (ret < 0) {
        snprintf(e->error, sizeof(e->error), "avcodec_open2 av1_nvenc: %d", ret);
        return -1;
    }
    e->sws = sws_getContext(e->src_w, e->src_h, AV_PIX_FMT_BGRA,
                            e->dst_w, e->dst_h, AV_PIX_FMT_NV12,
                            SWS_BILINEAR, NULL, NULL, NULL);
    if (!e->sws) {
        snprintf(e->error, sizeof(e->error), "sws_getContext");
        return -1;
    }
    e->cpu_frame = av_frame_alloc();
    e->pkt = av_packet_alloc();
    if (!e->cpu_frame || !e->pkt) {
        snprintf(e->error, sizeof(e->error), "allocation frame/packet");
        return -1;
    }
    e->cpu_frame->format = AV_PIX_FMT_NV12;
    e->cpu_frame->width = e->dst_w;
    e->cpu_frame->height = e->dst_h;
    ret = av_frame_get_buffer(e->cpu_frame, 32);
    if (ret < 0) {
        snprintf(e->error, sizeof(e->error), "av_frame_get_buffer cpu: %d", ret);
        return -1;
    }
    return 0;
}

int nvenc_init(nvenc_encoder* e, int src_w, int src_h, int dst_w, int dst_h, int fps, int bitrate)
{
    memset(e, 0, sizeof(*e));
    e->src_w = src_w;
    e->src_h = src_h;
    e->dst_w = dst_w;
    e->dst_h = dst_h;
    e->fps = fps > 0 ? fps : 60;
    return setup_encoder(e, bitrate);
}

void nvenc_uninit(nvenc_encoder* e)
{
    if (e->ctx) {
        avcodec_free_context(&e->ctx);
        e->ctx = NULL;
    }
    if (e->cpu_frame) {
        av_frame_free(&e->cpu_frame);
    }
    if (e->pkt) {
        av_packet_free(&e->pkt);
    }
    if (e->sws) {
        sws_freeContext(e->sws);
        e->sws = NULL;
    }
    av_buffer_unref(&e->hw_frames_ctx);
    av_buffer_unref(&e->hw_device_ctx);
}

static int drain_packets(nvenc_encoder* e, nvenc_packet_cb cb, void* opaque)
{
    for (;;) {
        int ret = avcodec_receive_packet(e->ctx, e->pkt);
        if (ret == AVERROR(EAGAIN) || ret == AVERROR_EOF)
            return 0;
        if (ret < 0) {
            snprintf(e->error, sizeof(e->error), "avcodec_receive_packet: %d", ret);
            return -1;
        }
        if (cb(e->pkt->data, e->pkt->size, e->pkt->pts,
               (e->pkt->flags & AV_PKT_FLAG_KEY) != 0, opaque) < 0) {
            av_packet_unref(e->pkt);
            return -1;
        }
        av_packet_unref(e->pkt);
    }
}

int nvenc_encode_frame(nvenc_encoder* e, const uint8_t* bgra, int src_stride,
                       nvenc_packet_cb cb, void* opaque)
{
    AVFrame* hw = NULL;
    const uint8_t* src_slices[4] = { bgra, NULL, NULL, NULL };
    int src_lines[4] = { src_stride, 0, 0, 0 };
    int ret;

    if (!e->ctx || !e->sws)
        return -1;
    ret = av_frame_make_writable(e->cpu_frame);
    if (ret < 0) {
        snprintf(e->error, sizeof(e->error), "av_frame_make_writable: %d", ret);
        return -1;
    }
    sws_scale(e->sws, src_slices, src_lines, 0, e->src_h,
              e->cpu_frame->data, e->cpu_frame->linesize);

    hw = av_frame_alloc();
    if (!hw) {
        snprintf(e->error, sizeof(e->error), "av_frame_alloc hw");
        return -1;
    }
    ret = av_hwframe_get_buffer(e->hw_frames_ctx, hw, 0);
    if (ret < 0) {
        av_frame_free(&hw);
        return 1;
    }
    ret = av_hwframe_transfer_data(hw, e->cpu_frame, 0);
    if (ret < 0) {
        av_frame_free(&hw);
        snprintf(e->error, sizeof(e->error), "av_hwframe_transfer_data: %d", ret);
        return -1;
    }
    hw->pts = e->frame_index++;
    hw->sample_aspect_ratio = (AVRational){ 1, 1 };

    ret = avcodec_send_frame(e->ctx, hw);
    av_frame_free(&hw);
    if (ret == AVERROR(EAGAIN))
        return 1;
    if (ret < 0) {
        snprintf(e->error, sizeof(e->error), "avcodec_send_frame: %d", ret);
        return -1;
    }
    return drain_packets(e, cb, opaque);
}

int nvenc_flush(nvenc_encoder* e, nvenc_packet_cb cb, void* opaque)
{
    int ret;
    if (!e->ctx)
        return 0;
    ret = avcodec_send_frame(e->ctx, NULL);
    if (ret < 0 && ret != AVERROR_EOF) {
        snprintf(e->error, sizeof(e->error), "avcodec_send_frame flush: %d", ret);
        return -1;
    }
    return drain_packets(e, cb, opaque);
}
