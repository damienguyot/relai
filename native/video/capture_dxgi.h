#pragma once

#define WIN32_LEAN_AND_MEAN
#define COBJMACROS
#include <windows.h>
#include <d3d11.h>
#include <dxgi1_2.h>
#include <stdint.h>

typedef struct {
    ID3D11Device* device;
    ID3D11DeviceContext* context;
    IDXGIOutputDuplication* dupl;
    DXGI_OUTPUT_DESC output_desc;
    int output_idx;
    int width;
    int height;
    int draw_mouse;
    int mouse_x;
    int mouse_y;

    ID3D11Texture2D* buffer_texture;
    ID3D11Texture2D* rt_texture;
    ID3D11Texture2D* staging_texture;

    ID3D11Texture2D* mouse_texture;
    ID3D11ShaderResourceView* mouse_srv;
    ID3D11Texture2D* mouse_xor_texture;
    ID3D11ShaderResourceView* mouse_xor_srv;

    ID3D11VertexShader* vs;
    ID3D11InputLayout* input_layout;
    ID3D11PixelShader* ps;
    ID3D11Buffer* const_buffer;
    ID3D11SamplerState* sampler;
    ID3D11BlendState* blend;
    ID3D11BlendState* blend_xor;

    int debug;
    char error[256];
} dxgi_capture;

int dxgi_capture_init(dxgi_capture* c, int output_idx, int draw_mouse, int debug);
void dxgi_capture_uninit(dxgi_capture* c);
/* Acquiert une nouvelle image, la copie en BGRA dans dst (stride = width*4).
 * Retourne 0 si ok (got_new=1), 0 avec got_new=0 si timeout, <0 en erreur. */
int dxgi_capture_frame(dxgi_capture* c, uint8_t* dst, int dst_stride, int* got_new);
