// Stubs des exports Go pour compiler plugin.c en DLL de test isolee.
#include <stdint.h>
#include <stdlib.h>

int goTs3Init(void) {
    return 0;
}

void goTs3Shutdown(void) {}

void goTs3Log(char* line) {
    (void)line;
}

void goTs3OnPacketFrom(uintptr_t session, char* payload) {
    (void)session;
    (void)payload;
}

void goTs3OnSessionConnected(uintptr_t session, int selfId) {
    (void)session;
    (void)selfId;
}

void goTs3OnSessionDisconnected(uintptr_t session) {
    (void)session;
}

void goTs3OnMenu(int id) {
    (void)id;
}

void goTs3OnTabState(int state, char* name, uintptr_t session) {
    (void)state;
    (void)name;
    (void)session;
}

char* goTs3QtCommand(char* cmd, char* payload) {
    (void)cmd;
    (void)payload;
    return NULL;
}

void goTs3QtFree(char* ptr) {
    free(ptr);
}

int goTs3IsDevMode(void) {
    return 0;
}
