#pragma once

#include <stddef.h>
#include <stdint.h>

#include <libavcodec/avcodec.h>
#include <libavutil/buffer.h>
#include <libavutil/frame.h>
#include <libavutil/hwcontext.h>
#include <libswscale/swscale.h>

typedef int (*nvenc_packet_cb)(const uint8_t* data, int size, int64_t pts, int key, void* opaque);

typedef struct {
    AVCodecContext* ctx;
    AVBufferRef* hw_device_ctx;
    AVBufferRef* hw_frames_ctx;
    SwsContext* sws;
    AVFrame* cpu_frame;
    AVPacket* pkt;
    int src_w;
    int src_h;
    int dst_w;
    int dst_h;
    int fps;
    int64_t frame_index;
    char error[256];
} nvenc_encoder;

int nvenc_init(nvenc_encoder* e, int src_w, int src_h, int dst_w, int dst_h, int fps, int bitrate);
void nvenc_uninit(nvenc_encoder* e);
/* Retourne 0 si encode, 1 si trame abandonnee (EAGAIN), <0 en erreur. */
int nvenc_encode_frame(nvenc_encoder* e, const uint8_t* bgra, int src_stride,
                       nvenc_packet_cb cb, void* opaque);
int nvenc_flush(nvenc_encoder* e, nvenc_packet_cb cb, void* opaque);
