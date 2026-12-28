#pragma once

// Pont d'automatisation local utilise uniquement par la suite E2E quand le
// marqueur de test "test_e2e" est present dans le dossier de donnees Qt.
void qtE2eStart();
void qtE2eStop();
void qtE2eForgetAfterAppDestroyed();
