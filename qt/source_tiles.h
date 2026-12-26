#pragma once

#include <QRect>
#include <QString>
#include <QVariantMap>
#include <QIcon>
#include <QListWidget>

// Liste de sources de partage avec deux modes d'affichage : liste classique et
// tuiles (3 colonnes, vignette visuelle 16:9 + libelle). Les apercus reels sont
// captures progressivement apres l'ouverture du dialogue, sans bloquer l'UI.
class SourceListWidget : public QListWidget {
public:
    explicit SourceListWidget(const QString& previewKind, QWidget* parent = nullptr);

    QListWidgetItem* addSourceItem(const QString& label, const QString& kind, const QVariantMap& source,
                                   const QRect& captureRect = QRect(), const QString& windowTitle = QString());
    QListWidgetItem* addPlaceholderItem(const QString& label);
    void setTileMode(bool tiles);
    bool tileMode() const {
        return tileMode_;
    }
    void schedulePreviews();

protected:
    void resizeEvent(QResizeEvent* event) override;
    bool viewportEvent(QEvent* event) override;

private:
    void updateTileLayout();
    void applyItemIcon(QListWidgetItem* item);
    void loadPreviewAt(int index);

    QString previewKind_;
    QIcon placeholderIcon_;
    bool tileMode_ = false;
};
