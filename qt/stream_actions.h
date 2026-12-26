#pragma once

#include <QJsonObject>

class QWidget;

// Flux complets partages entre les boutons de l'en-tete Stream, le menu
// contextuel et les actions personnalisees de la barre d'outils TS3.
// Le dialogue est presente par-dessus parent ; true signifie que l'action a
// ete confirmee et envoyee au plugin Go.
bool runShareFlow(QWidget* parent, const QJsonObject& state);
bool runOptionsFlow(QWidget* parent, const QJsonObject& state);
