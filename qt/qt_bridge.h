#pragma once

#include <QString>

// Proprietaire du dossier de donnees Qt, utilise par les logs, marqueurs et
// le pont de commandes vers le plugin Go. Initialise une fois par relaiqt_init.
void qtSetDataDir(const QString& dir);
