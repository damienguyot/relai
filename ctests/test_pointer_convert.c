#include "pointer_convert.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static int failures = 0;

#define CHECK(cond)                                                          \
    do {                                                                     \
        if (!(cond)) {                                                       \
            printf("FAIL %s:%d: %s\n", __FILE__, __LINE__, #cond);           \
            failures++;                                                      \
        }                                                                    \
    } while (0)

static int pixel_eq(const uint8_t* p, uint8_t b, uint8_t g, uint8_t r, uint8_t a) {
    return p[0] == b && p[1] == g && p[2] == r && p[3] == a;
}

static void test_mono_four_cases(void) {
    uint8_t input[2] = {0x60, 0x30}; // AND=0110, XOR=0011 : les 4 combinaisons
    uint8_t* rgba = NULL;
    uint8_t* xrgb = NULL;
    int w = 4, h = 2, pitch = 1;
    CHECK(pointer_convert_mono(input, &rgba, &xrgb, &w, &h, &pitch) == 0);
    CHECK(rgba != NULL && xrgb != NULL);
    if (!rgba || !xrgb) {
        free(rgba);
        free(xrgb);
        return;
    }
    CHECK(w == 4);
    CHECK(h == 1);
    CHECK(pitch == 16);
    // x0 : and=0 xor=0 -> rgba (0,0,0,255), xor nul
    CHECK(pixel_eq(rgba + 0, 0, 0, 0, 0xFF));
    CHECK(pixel_eq(xrgb + 0, 0, 0, 0, 0));
    // x1 : and=1 xor=0 -> rgba nul, xor nul
    CHECK(pixel_eq(rgba + 4, 0, 0, 0, 0));
    CHECK(pixel_eq(xrgb + 4, 0, 0, 0, 0));
    // x2 : and=1 xor=1 -> rgba nul, xor blanc
    CHECK(pixel_eq(rgba + 8, 0, 0, 0, 0));
    CHECK(pixel_eq(xrgb + 8, 0xFF, 0xFF, 0xFF, 0xFF));
    // x3 : and=0 xor=1 -> rgba blanc, xor nul
    CHECK(pixel_eq(rgba + 12, 0xFF, 0xFF, 0xFF, 0xFF));
    CHECK(pixel_eq(xrgb + 12, 0, 0, 0, 0));
    free(rgba);
    free(xrgb);
}

static void test_mono_two_rows_and_padding_bits(void) {
    // largeur 10 -> pitch 2 octets ; hauteur totale 4 -> 2 lignes reelles.
    // AND : ligne0 = 0x80,0x80 (x0=1, x9=1), ligne1 = 0xC0,0x00 (x0=1,x1=1)
    // XOR : ligne0 = 0x00,0x00, ligne1 = 0x40,0x00 (x1=1)
    uint8_t input[8] = {0x80, 0xC0, 0xC0, 0x00, 0x00, 0x00, 0x40, 0x00};
    uint8_t* rgba = NULL;
    uint8_t* xrgb = NULL;
    int w = 10, h = 4, pitch = 2;
    CHECK(pointer_convert_mono(input, &rgba, &xrgb, &w, &h, &pitch) == 0);
    CHECK(rgba != NULL && xrgb != NULL);
    if (!rgba || !xrgb) {
        free(rgba);
        free(xrgb);
        return;
    }
    CHECK(h == 2);
    CHECK(pitch == 40);
    // ligne 0 : x0 and=1 -> rgba nul ; x9 and=1 -> rgba nul ; x1=0 -> rgba noir opaque
    CHECK(pixel_eq(rgba + 0, 0, 0, 0, 0));
    CHECK(pixel_eq(rgba + 4, 0, 0, 0, 0xFF));
    CHECK(pixel_eq(rgba + 9 * 4, 0, 0, 0, 0));
    CHECK(pixel_eq(xrgb + 0, 0, 0, 0, 0));
    // ligne 1 : x0 and=1 xor=0 -> rgba nul ; x1 and=1 xor=1 -> xor blanc ;
    // x2 and=0 xor=0 -> rgba noir opaque.
    CHECK(pixel_eq(rgba + 40 + 0, 0, 0, 0, 0));
    CHECK(pixel_eq(xrgb + 40 + 4, 0xFF, 0xFF, 0xFF, 0xFF));
    CHECK(pixel_eq(rgba + 40 + 8, 0, 0, 0, 0xFF));
    free(rgba);
    free(xrgb);
}

static void test_mono_alloc_failure(void) {
    uint8_t input[2] = {0, 0};
    uint8_t* rgba = (uint8_t*)1;
    uint8_t* xrgb = (uint8_t*)1;
    int w = -1, h = 2, pitch = 1; // taille size_t enorme -> malloc echoue
    CHECK(pointer_convert_mono(input, &rgba, &xrgb, &w, &h, &pitch) == -1);
}

static void test_color_mask(void) {
    // largeur 1, hauteur 2, pitch 8 : 4 octets de padding par ligne.
    uint8_t input[16] = {
        1, 2, 3, 0,        0xAA, 0xBB, 0xCC, 0xDD,
        4, 5, 6, 0x42,     0x11, 0x22, 0x33, 0x44,
    };
    uint8_t* rgba = NULL;
    uint8_t* xrgb = NULL;
    CHECK(pointer_convert_color(input, &rgba, &xrgb, 1, 2, 8) == 0);
    CHECK(rgba != NULL && xrgb != NULL);
    if (!rgba || !xrgb) {
        free(rgba);
        free(xrgb);
        return;
    }
    // ligne 0 : alpha 0 -> rgba alpha FF, xor alpha 0, RGB conserve
    CHECK(pixel_eq(rgba + 0, 1, 2, 3, 0xFF));
    CHECK(pixel_eq(xrgb + 0, 1, 2, 3, 0x00));
    CHECK(memcmp(rgba + 4, input + 4, 4) == 0);
    CHECK(memcmp(xrgb + 4, input + 4, 4) == 0);
    // ligne 1 : alpha non nul -> rgba alpha 0, xor alpha FF
    CHECK(pixel_eq(rgba + 8, 4, 5, 6, 0x00));
    CHECK(pixel_eq(xrgb + 8, 4, 5, 6, 0xFF));
    CHECK(memcmp(rgba + 12, input + 12, 4) == 0);
    CHECK(memcmp(xrgb + 12, input + 12, 4) == 0);
    free(rgba);
    free(xrgb);
}
static void test_color_mask_alloc_failure(void) {
    uint8_t input[4] = {0, 0, 0, 0};
    uint8_t* rgba = (uint8_t*)1;
    uint8_t* xrgb = (uint8_t*)1;
    CHECK(pointer_convert_color(input, &rgba, &xrgb, 1, 1, -1) == -1);
}

int main(void) {
    test_mono_four_cases();
    test_mono_two_rows_and_padding_bits();
    test_mono_alloc_failure();
    test_color_mask();
    test_color_mask_alloc_failure();
    if (failures) {
        printf("RESULT failures=%d\n", failures);
        return 1;
    }
    printf("RESULT failures=0\n");
    return 0;
}
