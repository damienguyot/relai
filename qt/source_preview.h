#pragma once

#include <QImage>
#include <QPixmap>
#include <QRect>
#include <QString>

// Generation des apercus visuels des sources de partage (ecrans, fenetres).
// Capture GDI/WGC cote client TS3, sans processus externe ni acces reseau.
namespace preview {

QImage captureScreenRect(const QRect& rect);
QImage captureWindowTitle(const QString& title);

// Compose une vignette 16:9 (320x180) avec l'image capturee ou un visuel
// d'attente stylise selon le type de source.
QPixmap composePreview(const QImage& content);
QPixmap placeholder(const QString& kind);

} // namespace preview
