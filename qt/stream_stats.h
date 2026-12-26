#pragma once

#include <QColor>
#include <QList>
#include <QString>
#include <QVector>
#include <QWidget>

#include "theme.h"

class QLabel;
class QTimer;

struct StatsSeriesDef {
    QString name;
    QColor color;
};

// Graphique de telemetrie dessine a la main (QPainter) : courbes ou barres
// empilees, grille discrete, cible horizontale optionnelle.
class StatsChart : public QWidget {
public:
    enum class Mode { Lines, StackedBars };

    StatsChart(const Theme& theme, Mode mode, QWidget* parent = nullptr);

    void configure(const QString& title, const QString& unit, const QList<StatsSeriesDef>& defs, double target = 0.0,
                   const QString& targetLabel = QString());
    void setData(const QVector<QVector<double>>& values);
    void clearData();

    QSize minimumSizeHint() const override;
    QSize sizeHint() const override;

protected:
    void paintEvent(QPaintEvent* event) override;

private:
    struct Series {
        QString name;
        QColor color;
        QVector<double> values;
    };

    Theme theme_;
    Mode mode_;
    QString title_;
    QString unit_;
    QString targetLabel_;
    double target_ = 0.0;
    QList<Series> series_;
    int sampleCount_ = 0;
};

// Page "Statistiques" de l'onglet Parametres de mon stream : interroge la
// commande Go stream_stats toutes les 500 ms et met a jour les graphiques.
class StreamStatsPage : public QWidget {
public:
    StreamStatsPage(const Theme& theme, QWidget* parent = nullptr);

    void setActive(bool active);
    void refresh();

private:
    Theme theme_;
    QTimer* timer_ = nullptr;
    bool active_ = false;
    QLabel* readout_ = nullptr;
    QLabel* totals_ = nullptr;
    StatsChart* fpsChart_ = nullptr;
    StatsChart* dropChart_ = nullptr;
    StatsChart* bitrateChart_ = nullptr;
    StatsChart* frameTimeChart_ = nullptr;
};
