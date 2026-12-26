#pragma once

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef struct {
    int output_idx;
    int fps;
    int bitrate;
    int target_width;
    int target_height;
    int draw_mouse;
    int debug;
} rv_config;

typedef struct {
    uint64_t captured;
    uint64_t encoded;
    uint64_t dropped;
    uint64_t buffer_not_writable;
    uint64_t capture_skipped;
    int width;
    int height;
    int fps;
} rv_stats;

typedef struct rv_handle rv_handle;

__declspec(dllexport) rv_handle* rv_create(const rv_config* cfg);
__declspec(dllexport) int rv_start(rv_handle* h);
__declspec(dllexport) void rv_stop(rv_handle* h);
__declspec(dllexport) void rv_destroy(rv_handle* h);
__declspec(dllexport) int rv_read_frame(rv_handle* h, uint8_t* out, int cap, int timeout_ms);
__declspec(dllexport) void rv_get_stats(rv_handle* h, rv_stats* out);
__declspec(dllexport) int rv_get_capture_size(rv_handle* h, int* width, int* height);
__declspec(dllexport) int rv_last_error(rv_handle* h, char* out, int cap);

#ifdef __cplusplus
}
#endif
