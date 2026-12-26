#if !defined(_WIN32_WINNT) || _WIN32_WINNT < 0x0A00
#undef _WIN32_WINNT
#define _WIN32_WINNT 0x0A00
#endif

#define COBJMACROS
#include "capture_dxgi.h"

#include <initguid.h>
#include <dxgi1_5.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "vsrc_ddagrab_shaders.h"
#include "pointer_convert.h"

#ifndef DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2
#define DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 ((DPI_AWARENESS_CONTEXT)-4)
#endif

static void release_resource(void* resource)
{
    IUnknown** resp = (IUnknown**)resource;
    if (*resp) {
        IUnknown_Release(*resp);
        *resp = NULL;
    }
}

static void set_error(dxgi_capture* c, const char* msg, HRESULT hr)
{
    snprintf(c->error, sizeof(c->error), "%s (hr=0x%08lx)", msg, (unsigned long)hr);
}

static int create_pointer_tex(dxgi_capture* c, uint8_t* buf,
                              DXGI_OUTDUPL_POINTER_SHAPE_INFO* shape_info,
                              ID3D11Texture2D** out_tex,
                              ID3D11ShaderResourceView** res_view)
{
    D3D11_TEXTURE2D_DESC desc = { 0 };
    D3D11_SUBRESOURCE_DATA init_data = { 0 };
    D3D11_SHADER_RESOURCE_VIEW_DESC resource_desc = { 0 };
    HRESULT hr;

    desc.MipLevels = 1;
    desc.ArraySize = 1;
    desc.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
    desc.SampleDesc.Count = 1;
    desc.Usage = D3D11_USAGE_IMMUTABLE;
    desc.BindFlags = D3D11_BIND_SHADER_RESOURCE;
    desc.Width = shape_info->Width;
    desc.Height = shape_info->Height;
    init_data.pSysMem = buf;
    init_data.SysMemPitch = shape_info->Pitch;
    resource_desc.Format = desc.Format;
    resource_desc.ViewDimension = D3D11_SRV_DIMENSION_TEXTURE2D;
    resource_desc.Texture2D.MostDetailedMip = 0;
    resource_desc.Texture2D.MipLevels = 1;

    hr = ID3D11Device_CreateTexture2D(c->device, &desc, &init_data, out_tex);
    if (FAILED(hr)) {
        set_error(c, "CreateTexture2D pointer", hr);
        return -1;
    }
    hr = ID3D11Device_CreateShaderResourceView(c->device, (ID3D11Resource*)*out_tex, &resource_desc, res_view);
    if (FAILED(hr)) {
        release_resource(out_tex);
        set_error(c, "CreateShaderResourceView pointer", hr);
        return -1;
    }
    return 0;
}

static int update_mouse_pointer(dxgi_capture* c, DXGI_OUTDUPL_FRAME_INFO* frame_info)
{
    HRESULT hr;
    int ret = 0, ret2 = 0;

    if (frame_info->LastMouseUpdateTime.QuadPart == 0)
        return 0;

    if (frame_info->PointerPosition.Visible) {
        switch (c->output_desc.Rotation) {
        case DXGI_MODE_ROTATION_ROTATE90:
            c->mouse_x = frame_info->PointerPosition.Position.y;
            c->mouse_y = c->output_desc.DesktopCoordinates.right - c->output_desc.DesktopCoordinates.left -
                         frame_info->PointerPosition.Position.x - 1;
            break;
        case DXGI_MODE_ROTATION_ROTATE180:
            c->mouse_x = c->output_desc.DesktopCoordinates.right - c->output_desc.DesktopCoordinates.left -
                         frame_info->PointerPosition.Position.x - 1;
            c->mouse_y = c->output_desc.DesktopCoordinates.bottom - c->output_desc.DesktopCoordinates.top -
                         frame_info->PointerPosition.Position.y - 1;
            break;
        case DXGI_MODE_ROTATION_ROTATE270:
            c->mouse_x = c->output_desc.DesktopCoordinates.bottom - c->output_desc.DesktopCoordinates.top -
                         frame_info->PointerPosition.Position.y - 1;
            c->mouse_y = frame_info->PointerPosition.Position.x;
            break;
        default:
            c->mouse_x = frame_info->PointerPosition.Position.x;
            c->mouse_y = frame_info->PointerPosition.Position.y;
        }
    } else {
        c->mouse_x = c->mouse_y = -1;
    }

    if (frame_info->PointerShapeBufferSize) {
        UINT size = frame_info->PointerShapeBufferSize;
        DXGI_OUTDUPL_POINTER_SHAPE_INFO shape_info;
        uint8_t* rgba_buf = NULL;
        uint8_t* rgb_xor_buf = NULL;
        uint8_t* buf = (uint8_t*)malloc(size);
        if (!buf)
            return -1;
        hr = IDXGIOutputDuplication_GetFramePointerShape(c->dupl, size, buf, &size, &shape_info);
        if (FAILED(hr)) {
            free(buf);
            set_error(c, "GetFramePointerShape", hr);
            return -1;
        }
        if (shape_info.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MONOCHROME) {
            ret = pointer_convert_mono(buf, &rgba_buf, &rgb_xor_buf, (int*)&shape_info.Width,
                                      (int*)&shape_info.Height, (int*)&shape_info.Pitch);
            free(buf);
        } else if (shape_info.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_MASKED_COLOR) {
            ret = pointer_convert_color(buf, &rgba_buf, &rgb_xor_buf, (int)shape_info.Width,
                                   (int)shape_info.Height, (int)shape_info.Pitch);
            free(buf);
        } else if (shape_info.Type == DXGI_OUTDUPL_POINTER_SHAPE_TYPE_COLOR) {
            rgba_buf = buf;
        } else {
            free(buf);
            return 0;
        }
        if (ret < 0)
            return ret;
        release_resource(&c->mouse_srv);
        release_resource(&c->mouse_texture);
        release_resource(&c->mouse_xor_srv);
        release_resource(&c->mouse_xor_texture);
        ret = create_pointer_tex(c, rgba_buf, &shape_info, &c->mouse_texture, &c->mouse_srv);
        ret2 = rgb_xor_buf ? create_pointer_tex(c, rgb_xor_buf, &shape_info, &c->mouse_xor_texture,
                                               &c->mouse_xor_srv) : 0;
        free(rgba_buf);
        free(rgb_xor_buf);
        if (ret < 0)
            return ret;
        if (ret2 < 0)
            return ret2;
    }
    return 0;
}

typedef struct {
    float width;
    float height;
    uint64_t padding;
} const_buffer_data;

static const D3D11_INPUT_ELEMENT_DESC vertex_input_layout[] = {
    { "POSITION", 0, DXGI_FORMAT_R32G32B32_FLOAT, 0, 0, D3D11_INPUT_PER_VERTEX_DATA, 0 },
    { "TEXCOORD", 0, DXGI_FORMAT_R32G32_FLOAT, 0, 12, D3D11_INPUT_PER_VERTEX_DATA, 0 }
};

static int init_render_resources(dxgi_capture* c)
{
    D3D11_SAMPLER_DESC sampler_desc = { 0 };
    D3D11_BLEND_DESC blend_desc = { 0 };
    D3D11_BUFFER_DESC buffer_desc = { 0 };
    D3D11_SUBRESOURCE_DATA buffer_data = { 0 };
    const_buffer_data const_data = { 0 };
    HRESULT hr;

    hr = ID3D11Device_CreateVertexShader(c->device, vertex_shader_bytes,
                                         sizeof(vertex_shader_bytes) / sizeof(vertex_shader_bytes[0]),
                                         NULL, &c->vs);
    if (FAILED(hr)) {
        set_error(c, "CreateVertexShader", hr);
        return -1;
    }
    hr = ID3D11Device_CreateInputLayout(c->device, vertex_input_layout,
                                        sizeof(vertex_input_layout) / sizeof(vertex_input_layout[0]),
                                        vertex_shader_bytes,
                                        sizeof(vertex_shader_bytes) / sizeof(vertex_shader_bytes[0]),
                                        &c->input_layout);
    if (FAILED(hr)) {
        set_error(c, "CreateInputLayout", hr);
        return -1;
    }
    hr = ID3D11Device_CreatePixelShader(c->device, pixel_shader_bytes,
                                        sizeof(pixel_shader_bytes) / sizeof(pixel_shader_bytes[0]),
                                        NULL, &c->ps);
    if (FAILED(hr)) {
        set_error(c, "CreatePixelShader", hr);
        return -1;
    }
    const_data.width = (float)c->width;
    const_data.height = (float)c->height;
    buffer_data.pSysMem = &const_data;
    buffer_desc.ByteWidth = sizeof(const_data);
    buffer_desc.Usage = D3D11_USAGE_IMMUTABLE;
    buffer_desc.BindFlags = D3D11_BIND_CONSTANT_BUFFER;
    hr = ID3D11Device_CreateBuffer(c->device, &buffer_desc, &buffer_data, &c->const_buffer);
    if (FAILED(hr)) {
        set_error(c, "CreateBuffer const", hr);
        return -1;
    }
    sampler_desc.Filter = D3D11_FILTER_MIN_MAG_MIP_LINEAR;
    sampler_desc.AddressU = D3D11_TEXTURE_ADDRESS_CLAMP;
    sampler_desc.AddressV = D3D11_TEXTURE_ADDRESS_CLAMP;
    sampler_desc.AddressW = D3D11_TEXTURE_ADDRESS_CLAMP;
    sampler_desc.ComparisonFunc = D3D11_COMPARISON_NEVER;
    hr = ID3D11Device_CreateSamplerState(c->device, &sampler_desc, &c->sampler);
    if (FAILED(hr)) {
        set_error(c, "CreateSamplerState", hr);
        return -1;
    }
    blend_desc.AlphaToCoverageEnable = FALSE;
    blend_desc.IndependentBlendEnable = FALSE;
    blend_desc.RenderTarget[0].BlendEnable = TRUE;
    blend_desc.RenderTarget[0].SrcBlend = D3D11_BLEND_SRC_ALPHA;
    blend_desc.RenderTarget[0].DestBlend = D3D11_BLEND_INV_SRC_ALPHA;
    blend_desc.RenderTarget[0].BlendOp = D3D11_BLEND_OP_ADD;
    blend_desc.RenderTarget[0].SrcBlendAlpha = D3D11_BLEND_ONE;
    blend_desc.RenderTarget[0].DestBlendAlpha = D3D11_BLEND_ZERO;
    blend_desc.RenderTarget[0].BlendOpAlpha = D3D11_BLEND_OP_ADD;
    blend_desc.RenderTarget[0].RenderTargetWriteMask = D3D11_COLOR_WRITE_ENABLE_ALL;
    hr = ID3D11Device_CreateBlendState(c->device, &blend_desc, &c->blend);
    if (FAILED(hr)) {
        set_error(c, "CreateBlendState", hr);
        return -1;
    }
    blend_desc.RenderTarget[0].SrcBlend = D3D11_BLEND_INV_DEST_COLOR;
    blend_desc.RenderTarget[0].DestBlend = D3D11_BLEND_INV_SRC_COLOR;
    hr = ID3D11Device_CreateBlendState(c->device, &blend_desc, &c->blend_xor);
    if (FAILED(hr)) {
        set_error(c, "CreateBlendState xor", hr);
        return -1;
    }
    return 0;
}

static int draw_mouse_pointer(dxgi_capture* c, ID3D11Texture2D* frame_tex)
{
    ID3D11DeviceContext* devctx = c->context;
    D3D11_RENDER_TARGET_VIEW_DESC target_desc = { 0 };
    ID3D11RenderTargetView* target_view = NULL;
    ID3D11Buffer* vertex_buffer = NULL;
    D3D11_TEXTURE2D_DESC tex_desc, frame_desc;
    int num_vertices = 0;
    int x, y;
    HRESULT hr;

    if (!c->mouse_texture || c->mouse_x < 0 || c->mouse_y < 0)
        return 0;

    ID3D11Texture2D_GetDesc(c->mouse_texture, &tex_desc);
    ID3D11Texture2D_GetDesc(frame_tex, &frame_desc);
    x = c->mouse_x;
    y = c->mouse_y;
    if (x >= c->width || y >= c->height || -x >= (int)tex_desc.Width || -y >= (int)tex_desc.Height)
        return 0;

    target_desc.Format = frame_desc.Format;
    target_desc.ViewDimension = D3D11_RTV_DIMENSION_TEXTURE2D;
    target_desc.Texture2D.MipSlice = 0;
    hr = ID3D11Device_CreateRenderTargetView(c->device, (ID3D11Resource*)frame_tex, &target_desc,
                                             &target_view);
    if (FAILED(hr)) {
        set_error(c, "CreateRenderTargetView mouse", hr);
        return -1;
    }
    ID3D11DeviceContext_ClearState(devctx);
    {
        D3D11_VIEWPORT viewport = { 0, 0, (float)c->width, (float)c->height, 0.0f, 1.0f };
        ID3D11DeviceContext_RSSetViewports(devctx, 1, &viewport);
    }
    {
        FLOAT vertices[] = {
            (FLOAT)x, (FLOAT)(y + tex_desc.Height), 0.0f, 0.0f, 1.0f,
            (FLOAT)x, (FLOAT)y, 0.0f, 0.0f, 0.0f,
            (FLOAT)(x + tex_desc.Width), (FLOAT)(y + tex_desc.Height), 0.0f, 1.0f, 1.0f,
            (FLOAT)(x + tex_desc.Width), (FLOAT)y, 0.0f, 1.0f, 0.0f,
        };
        UINT stride = sizeof(FLOAT) * 5;
        UINT offset = 0;
        D3D11_SUBRESOURCE_DATA init_data = { 0 };
        D3D11_BUFFER_DESC buf_desc = { 0 };
        num_vertices = (int)(sizeof(vertices) / (sizeof(FLOAT) * 5));
        buf_desc.Usage = D3D11_USAGE_DEFAULT;
        buf_desc.BindFlags = D3D11_BIND_VERTEX_BUFFER;
        buf_desc.ByteWidth = sizeof(vertices);
        init_data.pSysMem = vertices;
        hr = ID3D11Device_CreateBuffer(c->device, &buf_desc, &init_data, &vertex_buffer);
        if (FAILED(hr)) {
            release_resource(&target_view);
            set_error(c, "CreateBuffer mouse", hr);
            return -1;
        }
        ID3D11DeviceContext_IASetVertexBuffers(devctx, 0, 1, &vertex_buffer, &stride, &offset);
        ID3D11DeviceContext_IASetInputLayout(devctx, c->input_layout);
        ID3D11DeviceContext_IASetPrimitiveTopology(devctx, D3D11_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP);
    }
    ID3D11DeviceContext_VSSetShader(devctx, c->vs, NULL, 0);
    ID3D11DeviceContext_VSSetConstantBuffers(devctx, 0, 1, &c->const_buffer);
    ID3D11DeviceContext_PSSetSamplers(devctx, 0, 1, &c->sampler);
    ID3D11DeviceContext_PSSetShaderResources(devctx, 0, 1, &c->mouse_srv);
    ID3D11DeviceContext_PSSetShader(devctx, c->ps, NULL, 0);
    ID3D11DeviceContext_OMSetBlendState(devctx, c->blend, NULL, 0xFFFFFFFF);
    ID3D11DeviceContext_OMSetRenderTargets(devctx, 1, &target_view, NULL);
    ID3D11DeviceContext_Draw(devctx, num_vertices, 0);
    if (c->mouse_xor_srv) {
        ID3D11DeviceContext_PSSetShaderResources(devctx, 0, 1, &c->mouse_xor_srv);
        ID3D11DeviceContext_OMSetBlendState(devctx, c->blend_xor, NULL, 0xFFFFFFFF);
        ID3D11DeviceContext_Draw(devctx, num_vertices, 0);
    }
    release_resource(&vertex_buffer);
    release_resource(&target_view);
    return 0;
}

int dxgi_capture_init(dxgi_capture* c, int output_idx, int draw_mouse, int debug)
{
    IDXGIDevice* dxgi_device = NULL;
    IDXGIAdapter* dxgi_adapter = NULL;
    IDXGIOutput* dxgi_output = NULL;
    IDXGIOutput1* dxgi_output1 = NULL;
    IDXGIOutput5* dxgi_output5 = NULL;
    D3D_FEATURE_LEVEL feature_level;
    D3D11_TEXTURE2D_DESC desc = { 0 };
    HRESULT hr;

    memset(c, 0, sizeof(*c));
    c->output_idx = output_idx;
    c->draw_mouse = draw_mouse;
    c->debug = debug;
    c->mouse_x = c->mouse_y = -1;

    hr = D3D11CreateDevice(NULL, D3D_DRIVER_TYPE_HARDWARE, NULL, D3D11_CREATE_DEVICE_BGRA_SUPPORT,
                           NULL, 0, D3D11_SDK_VERSION, &c->device, &feature_level, &c->context);
    if (FAILED(hr)) {
        set_error(c, "D3D11CreateDevice", hr);
        return -1;
    }
    hr = ID3D11Device_QueryInterface(c->device, &IID_IDXGIDevice, (void**)&dxgi_device);
    if (FAILED(hr)) {
        set_error(c, "QueryInterface IDXGIDevice", hr);
        goto fail;
    }
    hr = IDXGIDevice_GetParent(dxgi_device, &IID_IDXGIAdapter, (void**)&dxgi_adapter);
    IDXGIDevice_Release(dxgi_device);
    dxgi_device = NULL;
    if (FAILED(hr)) {
        set_error(c, "IDXGIDevice GetParent", hr);
        goto fail;
    }
    hr = IDXGIAdapter_EnumOutputs(dxgi_adapter, output_idx, &dxgi_output);
    IDXGIAdapter_Release(dxgi_adapter);
    dxgi_adapter = NULL;
    if (FAILED(hr)) {
        set_error(c, "IDXGIAdapter EnumOutputs", hr);
        goto fail;
    }
    hr = IDXGIOutput_GetDesc(dxgi_output, &c->output_desc);
    if (FAILED(hr)) {
        set_error(c, "IDXGIOutput GetDesc", hr);
        goto fail;
    }

    if (SUCCEEDED(IDXGIOutput_QueryInterface(dxgi_output, &IID_IDXGIOutput5, (void**)&dxgi_output5))) {
        DXGI_FORMAT formats[] = { DXGI_FORMAT_B8G8R8A8_UNORM };
        DPI_AWARENESS_CONTEXT prev = SetThreadDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
        hr = IDXGIOutput5_DuplicateOutput1(dxgi_output5, (IUnknown*)c->device, 0, 1, formats, &c->dupl);
        if (prev)
            SetThreadDpiAwarenessContext(prev);
        IDXGIOutput5_Release(dxgi_output5);
        dxgi_output5 = NULL;
    } else {
        hr = IDXGIOutput_QueryInterface(dxgi_output, &IID_IDXGIOutput1, (void**)&dxgi_output1);
        if (SUCCEEDED(hr)) {
            hr = IDXGIOutput1_DuplicateOutput(dxgi_output1, (IUnknown*)c->device, &c->dupl);
            IDXGIOutput1_Release(dxgi_output1);
        }
    }
    IDXGIOutput_Release(dxgi_output);
    dxgi_output = NULL;
    if (FAILED(hr)) {
        set_error(c, "DuplicateOutput", hr);
        goto fail;
    }

    c->width = c->output_desc.DesktopCoordinates.right - c->output_desc.DesktopCoordinates.left;
    c->height = c->output_desc.DesktopCoordinates.bottom - c->output_desc.DesktopCoordinates.top;
    if (c->width <= 0 || c->height <= 0) {
        snprintf(c->error, sizeof(c->error), "sortie DXGI %d dimensions invalides", output_idx);
        goto fail;
    }

    desc.Width = (UINT)c->width;
    desc.Height = (UINT)c->height;
    desc.MipLevels = 1;
    desc.ArraySize = 1;
    desc.Format = DXGI_FORMAT_B8G8R8A8_UNORM;
    desc.SampleDesc.Count = 1;
    desc.Usage = D3D11_USAGE_STAGING;
    desc.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
    hr = ID3D11Device_CreateTexture2D(c->device, &desc, NULL, &c->staging_texture);
    if (FAILED(hr)) {
        set_error(c, "CreateTexture2D staging", hr);
        goto fail;
    }
    if (draw_mouse) {
        if (init_render_resources(c) < 0)
            goto fail;
        desc.Usage = D3D11_USAGE_DEFAULT;
        desc.CPUAccessFlags = 0;
        desc.BindFlags = D3D11_BIND_RENDER_TARGET;
        hr = ID3D11Device_CreateTexture2D(c->device, &desc, NULL, &c->rt_texture);
        if (FAILED(hr)) {
            set_error(c, "CreateTexture2D render target", hr);
            goto fail;
        }
    }
    return 0;

fail:
    if (dxgi_device)
        IDXGIDevice_Release(dxgi_device);
    if (dxgi_adapter)
        IDXGIAdapter_Release(dxgi_adapter);
    if (dxgi_output)
        IDXGIOutput_Release(dxgi_output);
    if (dxgi_output1)
        IDXGIOutput1_Release(dxgi_output1);
    if (dxgi_output5)
        IDXGIOutput5_Release(dxgi_output5);
    dxgi_capture_uninit(c);
    return -1;
}

void dxgi_capture_uninit(dxgi_capture* c)
{
    release_resource(&c->blend_xor);
    release_resource(&c->blend);
    release_resource(&c->sampler);
    release_resource(&c->const_buffer);
    release_resource(&c->ps);
    release_resource(&c->input_layout);
    release_resource(&c->vs);
    release_resource(&c->mouse_xor_srv);
    release_resource(&c->mouse_xor_texture);
    release_resource(&c->mouse_srv);
    release_resource(&c->mouse_texture);
    release_resource(&c->staging_texture);
    release_resource(&c->rt_texture);
    release_resource(&c->buffer_texture);
    release_resource(&c->dupl);
    release_resource(&c->context);
    release_resource(&c->device);
}

int dxgi_capture_frame(dxgi_capture* c, uint8_t* dst, int dst_stride, int* got_new)
{
    DXGI_OUTDUPL_FRAME_INFO frame_info;
    IDXGIResource* desktop_resource = NULL;
    ID3D11Texture2D* desktop_texture = NULL;
    ID3D11Texture2D* source = NULL;
    D3D11_MAPPED_SUBRESOURCE map = { 0 };
    HRESULT hr;
    int y;

    *got_new = 0;
    memset(&frame_info, 0, sizeof(frame_info));
    hr = IDXGIOutputDuplication_AcquireNextFrame(c->dupl, 0, &frame_info, &desktop_resource);
    if (hr == DXGI_ERROR_WAIT_TIMEOUT)
        return 0;
    if (FAILED(hr)) {
        set_error(c, "AcquireNextFrame", hr);
        return -1;
    }

    if (c->draw_mouse) {
        if (update_mouse_pointer(c, &frame_info) < 0) {
            if (desktop_resource)
                IDXGIResource_Release(desktop_resource);
            IDXGIOutputDuplication_ReleaseFrame(c->dupl);
            return -1;
        }
    }

    if (frame_info.LastPresentTime.QuadPart && frame_info.AccumulatedFrames) {
        hr = IDXGIResource_QueryInterface(desktop_resource, &IID_ID3D11Texture2D,
                                          (void**)&desktop_texture);
        if (FAILED(hr)) {
            IDXGIResource_Release(desktop_resource);
            IDXGIOutputDuplication_ReleaseFrame(c->dupl);
            set_error(c, "QueryInterface desktop texture", hr);
            return -1;
        }
        if (!c->buffer_texture) {
            D3D11_TEXTURE2D_DESC desc;
            ID3D11Texture2D_GetDesc(desktop_texture, &desc);
            desc.Usage = D3D11_USAGE_DEFAULT;
            desc.BindFlags = 0;
            desc.CPUAccessFlags = 0;
            desc.MiscFlags = 0;
            hr = ID3D11Device_CreateTexture2D(c->device, &desc, NULL, &c->buffer_texture);
            if (FAILED(hr)) {
                ID3D11Texture2D_Release(desktop_texture);
                IDXGIResource_Release(desktop_resource);
                IDXGIOutputDuplication_ReleaseFrame(c->dupl);
                set_error(c, "CreateTexture2D buffer", hr);
                return -1;
            }
        }
        ID3D11DeviceContext_CopyResource(c->context, (ID3D11Resource*)c->buffer_texture,
                                         (ID3D11Resource*)desktop_texture);
        ID3D11Texture2D_Release(desktop_texture);
        source = c->buffer_texture;
    } else if (frame_info.LastMouseUpdateTime.QuadPart && c->buffer_texture) {
        source = c->buffer_texture;
    }
    if (desktop_resource)
        IDXGIResource_Release(desktop_resource);
    hr = IDXGIOutputDuplication_ReleaseFrame(c->dupl);
    if (FAILED(hr)) {
        set_error(c, "ReleaseFrame", hr);
        return -1;
    }
    if (!source)
        return 0;

    if (c->draw_mouse) {
        ID3D11DeviceContext_CopyResource(c->context, (ID3D11Resource*)c->rt_texture,
                                         (ID3D11Resource*)source);
        if (draw_mouse_pointer(c, c->rt_texture) < 0)
            return -1;
        source = c->rt_texture;
    }
    ID3D11DeviceContext_CopyResource(c->context, (ID3D11Resource*)c->staging_texture,
                                     (ID3D11Resource*)source);
    hr = ID3D11DeviceContext_Map(c->context, (ID3D11Resource*)c->staging_texture, 0,
                                 D3D11_MAP_READ, 0, &map);
    if (FAILED(hr)) {
        set_error(c, "Map staging", hr);
        return -1;
    }
    for (y = 0; y < c->height; y++) {
        memcpy(dst + (size_t)y * dst_stride,
               (const uint8_t*)map.pData + (size_t)y * map.RowPitch,
               (size_t)c->width * 4);
    }
    ID3D11DeviceContext_Unmap(c->context, (ID3D11Resource*)c->staging_texture, 0);
    *got_new = 1;
    return 0;
}
