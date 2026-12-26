#pragma once
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

int relai_native_send_on(uintptr_t self, const char* line);
int relai_playback_wave_volume_db(float* out);
void relai_poll_tab(void);
uintptr_t relai_find_main_window(void);
int relai_module_directory(char* buf, int cap);
int relai_client_lib_version(char* buf, int cap);
void relai_log_error(const char* message);
void relai_hook_install(void);
void relai_hook_uninstall(void);

#ifdef __cplusplus
}
#endif
