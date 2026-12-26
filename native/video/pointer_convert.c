#include "pointer_convert.h"

#include <stdlib.h>
#include <string.h>

int pointer_convert_mono(const uint8_t* input, uint8_t** rgba_out, uint8_t** xor_out, int* width, int* height,
                         int* pitch) {
    int w = *width, h = *height, p = *pitch;
    int real_height = h / 2;
    int size = real_height * p;
    uint8_t* output = (uint8_t*)malloc((size_t)real_height * (size_t)w * 4);
    uint8_t* output_xor = (uint8_t*)malloc((size_t)real_height * (size_t)w * 4);
    if (!output || !output_xor) {
        free(output);
        free(output_xor);
        return -1;
    }
    for (int y = 0; y < real_height; y++) {
        for (int x = 0; x < w; x++) {
            int in_pos = (y * p) + (x / 8);
            int out_pos = 4 * ((y * w) + x);
            int and_val = (input[in_pos] >> (7 - (x % 8))) & 1;
            int xor_val = (input[in_pos + size] >> (7 - (x % 8))) & 1;
            if (!and_val && !xor_val) {
                memset(&output[out_pos], 0, 4);
                output[out_pos + 3] = 0xFF;
                memset(&output_xor[out_pos], 0, 4);
            } else if (and_val && !xor_val) {
                memset(&output[out_pos], 0, 4);
                memset(&output_xor[out_pos], 0, 4);
            } else if (!and_val && xor_val) {
                memset(&output[out_pos], 0xFF, 4);
                memset(&output_xor[out_pos], 0, 4);
            } else {
                memset(&output[out_pos], 0, 4);
                memset(&output_xor[out_pos], 0xFF, 4);
            }
        }
    }
    *pitch = w * 4;
    *height = real_height;
    *rgba_out = output;
    *xor_out = output_xor;
    return 0;
}

int pointer_convert_color(const uint8_t* input, uint8_t** rgba_out, uint8_t** xor_out, int width, int height,
                          int pitch) {
    int size = height * pitch;
    uint8_t* output = (uint8_t*)malloc((size_t)size);
    uint8_t* output_xor = (uint8_t*)malloc((size_t)size);
    if (!output || !output_xor) {
        free(output);
        free(output_xor);
        return -1;
    }
    memcpy(output, input, (size_t)size);
    memcpy(output_xor, input, (size_t)size);
    for (int y = 0; y < height; y++) {
        for (int x = 0; x < width; x++) {
            int pos = (y * pitch) + (4 * x) + 3;
            output[pos] = input[pos] ? 0 : 0xFF;
            output_xor[pos] = input[pos] ? 0xFF : 0;
        }
    }
    *rgba_out = output;
    *xor_out = output_xor;
    return 0;
}
