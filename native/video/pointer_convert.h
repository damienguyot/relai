#pragma once
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// Conversions pures des masques de curseur DXGI (monochrome AND/XOR et
// couleur), sans dependance D3D. Testees par ctests/test_pointer_convert.c.

// Convertit un masque monochrome (AND puis XOR) en deux images BGRA
// (size = width*height*4). Met a jour *pitch (bytes) et *height (hauteur
// reelle = height/2). Retourne 0 ou -1 (allocation).
int pointer_convert_mono(const uint8_t* input, uint8_t** rgba_out, uint8_t** xor_out, int* width, int* height,
                         int* pitch);

// Convertit un masque couleur 32 bits : inverse alpha dans output et
// output_xor (RGB recopie). Retourne 0 ou -1 (allocation).
int pointer_convert_color(const uint8_t* input, uint8_t** rgba_out, uint8_t** xor_out, int width, int height,
                          int pitch);

#ifdef __cplusplus
}
#endif
