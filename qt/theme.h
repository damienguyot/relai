#pragma once

#include <QColor>
#include <QIcon>
#include <QString>

class QWidget;

// Palette effective du theme TS3 (QSS + QPalette) : le panneau reprend les
// couleurs du conteneur et d'InfoFrame pour rester dans le theme utilisateur.
struct Theme {
    QColor content; // fond des zones de contenu (InfoFrame, arbre, chat)
    QColor chrome;  // fond des barres (fenetre, barre d'onglets)
    QColor text;
    QColor selectedText;
    QColor accent;
    QColor border;
    QColor muted;
    QColor card;
};

QColor mixColor(const QColor& from, const QColor& to, qreal t);
Theme resolveTheme(QWidget* infoFrame, QWidget* container);
QIcon makeTabIcon(const QString& kind, const Theme& theme);
