#include "source_preview.h"

#include <windows.h>

#include <QColor>
#include <QLinearGradient>
#include <QPainter>
#include <QPainterPath>
#include <QPen>
#include <QPolygonF>

#include <functional>

namespace preview {
namespace {

constexpr int kPreviewWidth = 320;
constexpr int kPreviewHeight = 180;
#ifndef PW_RENDERFULLCONTENT
constexpr UINT kPrintWindowFullContent = 0x00000002;
#else
constexpr UINT kPrintWindowFullContent = PW_RENDERFULLCONTENT;
#endif

class ThreadDpiScope {
public:
    ThreadDpiScope() {
        using SetDpiContextFn = HANDLE(WINAPI*)(HANDLE);
        static SetDpiContextFn fn = reinterpret_cast<SetDpiContextFn>(
            GetProcAddress(GetModuleHandleW(L"user32.dll"), "SetThreadDpiAwarenessContext"));
        if (fn) {
            previous_ = fn(reinterpret_cast<HANDLE>(static_cast<intptr_t>(-4)));
            active_ = previous_ != nullptr;
        }
    }
    ~ThreadDpiScope() {
        if (active_) {
            using SetDpiContextFn = HANDLE(WINAPI*)(HANDLE);
            static SetDpiContextFn fn = reinterpret_cast<SetDpiContextFn>(
                GetProcAddress(GetModuleHandleW(L"user32.dll"), "SetThreadDpiAwarenessContext"));
            if (fn)
                fn(previous_);
        }
    }

private:
    HANDLE previous_ = nullptr;
    bool active_ = false;
};

QImage captureDib(int width, int height, const std::function<bool(HDC)>& render) {
    if (width <= 0 || height <= 0 || width > 8192 || height > 8192)
        return QImage();
    BITMAPINFO bmi{};
    bmi.bmiHeader.biSize = sizeof(BITMAPINFOHEADER);
    bmi.bmiHeader.biWidth = width;
    bmi.bmiHeader.biHeight = -height;
    bmi.bmiHeader.biPlanes = 1;
    bmi.bmiHeader.biBitCount = 32;
    bmi.bmiHeader.biCompression = BI_RGB;
    HDC screen = GetDC(nullptr);
    HDC mem = CreateCompatibleDC(screen);
    void* bits = nullptr;
    HBITMAP bitmap = CreateDIBSection(screen, &bmi, DIB_RGB_COLORS, &bits, nullptr, 0);
    bool rendered = false;
    if (mem && bitmap && bits) {
        HGDIOBJ old = SelectObject(mem, bitmap);
        SetStretchBltMode(mem, HALFTONE);
        SetBrushOrgEx(mem, 0, 0, nullptr);
        rendered = render(mem);
        SelectObject(mem, old);
    }
    QImage image;
    if (rendered && bits) {
        image = QImage(width, height, QImage::Format_RGB32);
        for (int y = 0; y < height; ++y) {
            const auto* src = static_cast<const uchar*>(bits) + static_cast<size_t>(y) * width * 4;
            auto* dst = reinterpret_cast<QRgb*>(image.scanLine(y));
            for (int x = 0; x < width; ++x) {
                const auto* px = reinterpret_cast<const uchar*>(src + x * 4);
                dst[x] = qRgb(px[2], px[1], px[0]);
            }
        }
    }
    if (bitmap)
        DeleteObject(bitmap);
    if (mem)
        DeleteDC(mem);
    if (screen)
        ReleaseDC(nullptr, screen);
    return image;
}

QPainterPath roundedPreviewPath() {
    QPainterPath path;
    path.addRoundedRect(QRectF(0.5, 0.5, kPreviewWidth - 1.0, kPreviewHeight - 1.0), 10.0, 10.0);
    return path;
}

} // namespace

QImage captureScreenRect(const QRect& rect) {
    QRect r = rect;
    if (!r.isValid() || r.width() <= 0 || r.height() <= 0) {
        const int x = GetSystemMetrics(SM_XVIRTUALSCREEN);
        const int y = GetSystemMetrics(SM_YVIRTUALSCREEN);
        const int w = GetSystemMetrics(SM_CXVIRTUALSCREEN);
        const int h = GetSystemMetrics(SM_CYVIRTUALSCREEN);
        r = QRect(x, y, w, h);
    }
    if (r.width() <= 0 || r.height() <= 0)
        return QImage();
    QSize fit = r.size();
    fit.scale(kPreviewWidth, kPreviewHeight, Qt::KeepAspectRatio);
    if (fit.width() < 1 || fit.height() < 1)
        return QImage();
    ThreadDpiScope dpi;
    return captureDib(fit.width(), fit.height(), [&](HDC mem) {
        HDC screen = GetDC(nullptr);
        if (!screen)
            return false;
        const BOOL ok = StretchBlt(mem, 0, 0, fit.width(), fit.height(), screen, r.x(), r.y(), r.width(), r.height(),
                                   SRCCOPY | CAPTUREBLT);
        ReleaseDC(nullptr, screen);
        return ok != 0;
    });
}

QImage captureWindowTitle(const QString& title) {
    const QString trimmed = title.trimmed();
    if (trimmed.isEmpty())
        return QImage();
    const std::wstring wide = trimmed.toStdWString();
    HWND hwnd = FindWindowW(nullptr, wide.c_str());
    if (!hwnd || !IsWindow(hwnd))
        return QImage();
    RECT wr{};
    if (!GetWindowRect(hwnd, &wr))
        return QImage();
    const int w = wr.right - wr.left;
    const int h = wr.bottom - wr.top;
    if (w <= 0 || h <= 0 || w > 4096 || h > 4096)
        return QImage();
    QImage full = captureDib(w, h, [&](HDC mem) {
        if (PrintWindow(hwnd, mem, kPrintWindowFullContent) != 0)
            return true;
        if (PrintWindow(hwnd, mem, 0) != 0)
            return true;
        HDC windowDc = GetWindowDC(hwnd);
        if (!windowDc)
            return false;
        const BOOL ok = BitBlt(mem, 0, 0, w, h, windowDc, 0, 0, SRCCOPY | CAPTUREBLT);
        ReleaseDC(hwnd, windowDc);
        return ok != 0;
    });
    if (full.isNull())
        return QImage();
    return full.scaled(kPreviewWidth, kPreviewHeight, Qt::KeepAspectRatio, Qt::SmoothTransformation);
}

QPixmap composePreview(const QImage& content) {
    QImage canvas(kPreviewWidth, kPreviewHeight, QImage::Format_ARGB32_Premultiplied);
    canvas.fill(Qt::transparent);
    QPainter p(&canvas);
    p.setRenderHint(QPainter::Antialiasing, true);
    const QPainterPath path = roundedPreviewPath();
    p.fillPath(path, QColor(17, 21, 29));
    if (!content.isNull()) {
        p.save();
        p.setClipPath(path);
        const QImage scaled =
            content.scaled(kPreviewWidth, kPreviewHeight, Qt::KeepAspectRatio, Qt::SmoothTransformation);
        const QRect target((kPreviewWidth - scaled.width()) / 2, (kPreviewHeight - scaled.height()) / 2, scaled.width(),
                           scaled.height());
        p.drawImage(target, scaled);
        p.restore();
    }
    p.setPen(QPen(QColor(255, 255, 255, 34), 1.0));
    p.setBrush(Qt::NoBrush);
    p.drawPath(path);
    return QPixmap::fromImage(canvas);
}

QPixmap placeholder(const QString& kind) {
    QImage canvas(kPreviewWidth, kPreviewHeight, QImage::Format_ARGB32_Premultiplied);
    canvas.fill(Qt::transparent);
    QPainter p(&canvas);
    p.setRenderHint(QPainter::Antialiasing, true);
    const QPainterPath path = roundedPreviewPath();
    QLinearGradient background(0, 0, 0, kPreviewHeight);
    background.setColorAt(0.0, QColor(38, 44, 58));
    background.setColorAt(1.0, QColor(20, 24, 32));
    p.fillPath(path, background);
    p.save();
    p.setClipPath(path);
    QLinearGradient glow(0, 0, kPreviewWidth, kPreviewHeight);
    glow.setColorAt(0.0, QColor(96, 165, 250, 34));
    glow.setColorAt(0.5, QColor(96, 165, 250, 0));
    p.fillRect(QRect(0, 0, kPreviewWidth, kPreviewHeight), glow);
    p.restore();

    QPen pen(QColor(147, 197, 253, 220), 3.0, Qt::SolidLine, Qt::RoundCap, Qt::RoundJoin);
    p.setPen(pen);
    p.setBrush(QColor(30, 41, 59, 180));
    if (kind == QLatin1String("camera")) {
        p.drawRoundedRect(QRectF(106, 64, 108, 62), 8.0, 8.0);
        p.drawEllipse(QPointF(160, 95), 19.0, 19.0);
        p.setBrush(QColor(147, 197, 253, 220));
        p.drawEllipse(QPointF(160, 95), 7.0, 7.0);
        p.setBrush(Qt::NoBrush);
        p.drawRoundedRect(QRectF(132, 54, 56, 12), 4.0, 4.0);
    } else if (kind == QLatin1String("window")) {
        p.drawRoundedRect(QRectF(84, 42, 152, 96), 7.0, 7.0);
        p.drawLine(QPointF(84, 64), QPointF(236, 64));
        p.setBrush(QColor(147, 197, 253, 220));
        p.setPen(Qt::NoPen);
        p.drawEllipse(QPointF(98, 53), 3.0, 3.0);
        p.drawEllipse(QPointF(110, 53), 3.0, 3.0);
        p.drawEllipse(QPointF(122, 53), 3.0, 3.0);
        p.setPen(pen);
        p.setBrush(Qt::NoBrush);
        p.drawLine(QPointF(102, 82), QPointF(180, 82));
        p.drawLine(QPointF(102, 99), QPointF(208, 99));
        p.drawLine(QPointF(102, 116), QPointF(164, 116));
    } else if (kind == QLatin1String("screen")) {
        p.drawRoundedRect(QRectF(76, 44, 130, 80), 7.0, 7.0);
        p.drawRoundedRect(QRectF(128, 62, 116, 74), 7.0, 7.0);
        p.fillRect(QRectF(128, 62, 116, 74), QColor(25, 33, 47, 235));
        p.drawRoundedRect(QRectF(128, 62, 116, 74), 7.0, 7.0);
        p.drawLine(QPointF(148, 144), QPointF(224, 144));
    } else {
        p.drawRoundedRect(QRectF(92, 46, 136, 82), 7.0, 7.0);
        p.drawLine(QPointF(160, 128), QPointF(160, 140));
        p.drawLine(QPointF(128, 143), QPointF(192, 143));
    }
    p.setPen(QPen(QColor(255, 255, 255, 34), 1.0));
    p.setBrush(Qt::NoBrush);
    p.drawPath(path);
    return QPixmap::fromImage(canvas);
}

} // namespace preview
