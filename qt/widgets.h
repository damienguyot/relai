#pragma once

#include <QImage>
#include <QList>
#include <QPointer>
#include <QScrollArea>
#include <QSize>
#include <QSlider>
#include <QStackedWidget>
#include <QString>
#include <QWidget>

#include <functional>

#include "theme.h"

class QMouseEvent;

// Conteneur de panneau sans plancher de taille : le splitter hote peut le
// compresser librement, ses enfants gerant le defilement.
class CollapsiblePane : public QWidget {
public:
    explicit CollapsiblePane(QWidget* parent = nullptr);
    QSize minimumSizeHint() const override;
};

// Page defilable dont la taille minimale n'impose aucun plancher au panneau :
// le contenu reste accessible par ascenseur quand la page est compressee.
class ScrollPage : public QScrollArea {
public:
    explicit ScrollPage(QWidget* parent = nullptr);
    QSize minimumSizeHint() const override;
};

// Pile qui ne rapporte que la taille de la page courante : une page cachee ne
// peut plus imposer sa hauteur ou sa largeur minimale au panneau parent.
class ActivePageStack : public QStackedWidget {
public:
    explicit ActivePageStack(QWidget* parent = nullptr);
    QSize sizeHint() const override;
    QSize minimumSizeHint() const override;
};

// Barre horizontale responsive : aligne un groupe a gauche et un groupe a
// droite sur une ligne si la place le permet, sinon replie les controles sur
// plusieurs lignes (aucune largeur minimale imposee au panneau).
class ResponsiveBar : public QWidget {
public:
    ResponsiveBar(QWidget* parent, int mh, int mt, int mb, int spacing)
        : QWidget(parent), mh_(mh), mt_(mt), mb_(mb), sp_(spacing) {
        setSizePolicy(QSizePolicy::Expanding, QSizePolicy::Fixed);
    }

    void addLeft(QWidget* w) {
        left_.append(w);
        w->setParent(this);
    }
    void addRight(QWidget* w) {
        right_.append(w);
        w->setParent(this);
    }

    void refresh() {
        relayout();
    }
    QSize minimumSizeHint() const override {
        return QSize(0, QWidget::minimumSizeHint().height());
    }

protected:
    void resizeEvent(QResizeEvent* event) override {
        QWidget::resizeEvent(event);
        relayout();
    }

private:
    static int prefWidth(QWidget* w) {
        if (qobject_cast<QSlider*>(w))
            return 130;
        return w->sizeHint().width();
    }

    void relayout() {
        if (left_.isEmpty() && right_.isEmpty())
            return;
        const int width = this->width();
        const int avail = qMax(0, width - 2 * mh_);
        int rowH = 24;
        for (QWidget* w : left_)
            if (w && !w->isHidden())
                rowH = qMax(rowH, w->sizeHint().height());
        for (QWidget* w : right_)
            if (w && !w->isHidden())
                rowH = qMax(rowH, w->sizeHint().height());

        int leftW = 0, leftCount = 0;
        for (QWidget* w : left_) {
            if (!w || w->isHidden())
                continue;
            leftW += qMin(prefWidth(w), avail);
            ++leftCount;
        }
        if (leftCount > 1)
            leftW += sp_ * (leftCount - 1);
        int rightW = 0, rightCount = 0;
        for (QWidget* w : right_) {
            if (!w || w->isHidden())
                continue;
            rightW += qMin(prefWidth(w), avail);
            ++rightCount;
        }
        if (rightCount > 1)
            rightW += sp_ * (rightCount - 1);

        const bool fitOneRow =
            leftCount > 0 && rightCount > 0 ? (leftW + sp_ + rightW <= avail) : (leftW + rightW <= avail);

        if (fitOneRow) {
            int x = mh_;
            for (QWidget* w : left_) {
                if (!w || w->isHidden())
                    continue;
                const int ww = qMin(prefWidth(w), avail);
                const int hh = qMin(w->sizeHint().height(), rowH);
                w->setGeometry(x, mt_ + (rowH - hh) / 2, ww, hh);
                x += ww + sp_;
            }
            int rx = width - mh_ - rightW;
            for (QWidget* w : right_) {
                if (!w || w->isHidden())
                    continue;
                const int ww = qMin(prefWidth(w), avail);
                const int hh = qMin(w->sizeHint().height(), rowH);
                w->setGeometry(rx, mt_ + (rowH - hh) / 2, ww, hh);
                rx += ww + sp_;
            }
            const int targetH = mt_ + rowH + mb_;
            if (height() != targetH)
                setFixedHeight(targetH);
            return;
        }

        int x = mh_;
        int y = mt_;
        bool rowHasItem = false;
        auto place = [&](QWidget* w) {
            if (!w || w->isHidden())
                return;
            const int ww = qMin(prefWidth(w), avail);
            if (rowHasItem && x > mh_ && x + ww > width - mh_) {
                x = mh_;
                y += rowH + sp_;
                rowHasItem = false;
            }
            const int hh = qMin(w->sizeHint().height(), rowH);
            w->setGeometry(x, y + (rowH - hh) / 2, ww, hh);
            x += ww + sp_;
            rowHasItem = true;
        };
        for (QWidget* w : left_)
            place(w);
        for (QWidget* w : right_)
            place(w);
        const int targetH = y + rowH + mb_;
        if (height() != targetH)
            setFixedHeight(targetH);
    }

    QList<QPointer<QWidget>> left_;
    QList<QPointer<QWidget>> right_;
    int mh_, mt_, mb_, sp_;
};

// Affiche la derniere image BGRA recue (convertie en QImage) avec ratio
// conserve, ou un texte d'attente titre/sous-titre.
class VideoWidget : public QWidget {
public:
    explicit VideoWidget(QWidget* parent, const Theme& theme);

    void setFrame(const QImage& image);
    void clearFrame();
    void setPlaceholder(const QString& title, const QString& subtitle);
    void setErrorMessage(const QString& message);
    QString errorMessage() const {
        return error_;
    }
    bool hasFrame() const {
        return hasFrame_;
    }
    QSize frameSize() const {
        return frame_.size();
    }
    void setContextMenuHandler(std::function<void(const QPoint&)> handler) {
        contextMenuHandler_ = std::move(handler);
    }
    void setDoubleClickHandler(std::function<void()> handler) {
        doubleClickHandler_ = std::move(handler);
    }

protected:
    void paintEvent(QPaintEvent* event) override;
    void contextMenuEvent(QContextMenuEvent* event) override;
    void mouseDoubleClickEvent(QMouseEvent* event) override;

private:
    Theme theme_;
    QImage frame_;
    QString title_;
    QString subtitle_;
    QString error_;
    bool hasFrame_ = false;
    std::function<void(const QPoint&)> contextMenuHandler_;
    std::function<void()> doubleClickHandler_;
};
