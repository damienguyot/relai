cmake_minimum_required(VERSION 3.21)
project(relai VERSION 1.1.0 LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
set(CMAKE_AUTORCC ON)

if(NOT WIN32)
    message(FATAL_ERROR "Relai se compile sous Windows uniquement (MSVC, Qt MSVC2019, MCI)")
endif()

if(DEFINED ENV{QT_DIR} AND NOT "$ENV{QT_DIR}" STREQUAL "")
    list(PREPEND CMAKE_PREFIX_PATH "$ENV{QT_DIR}")
endif()
find_package(Qt5 5.15.2 EXACT REQUIRED COMPONENTS Core Gui Widgets Sql)

if(MSVC)
    add_compile_options(/utf-8 /EHsc /W4 /WX /permissive- /Zc:__cplusplus /external:anglebrackets /external:W0)
    add_compile_options("$<$<COMPILE_LANGUAGE:CXX>:/FI${CMAKE_CURRENT_SOURCE_DIR}/qt/msvc_stdext_compat.h>")
    add_compile_definitions(UNICODE _UNICODE)
endif()

option(RELAI_ENABLE_ANALYZE "Analyse statique MSVC (/analyze) sur les cibles du projet" OFF)
option(RELAI_ENABLE_ASAN "Instrumente AddressSanitizer les executables autonomes (tests Qt, relai-audio)" OFF)
if(MSVC AND RELAI_ENABLE_ANALYZE)
    # /analyze:WX- : les avertissements d'analyse ne bloquent pas le build (Qt
    # 5.15 declenche C6011/C6326 dans ses propres en-tetes sous VS2019) ; le
    # script scripts\analyze-cpp.ps1 filtre les fichiers du projet et echoue.
    add_compile_options(/analyze /analyze:WX-)
endif()

function(relai_enable_asan target)
    if(MSVC AND RELAI_ENABLE_ASAN)
        # MSVC 19.29+ : le drapeau compilateur suffit, la bibliotheque runtime
        # ASan x64 (composant VS "C++ AddressSanitizer") est liee par directive.
        target_compile_options(${target} PRIVATE /fsanitize=address)
    endif()
endfunction()

function(relai_set_output_dir target dir)
    foreach(suffix "" _DEBUG _RELEASE _RELWITHDEBINFO _MINSIZEREL)
        set_target_properties(${target} PROPERTIES
            RUNTIME_OUTPUT_DIRECTORY${suffix} "${dir}"
            LIBRARY_OUTPUT_DIRECTORY${suffix} "${dir}"
            ARCHIVE_OUTPUT_DIRECTORY${suffix} "${dir}")
    endforeach()
endfunction()

set(RELAI_QT_SOURCES
    helper/cmd/ts3plugin/ts3_compat.c
    qt/relaiqt.cpp
    qt/i18n.cpp
    qt/i18n.qrc
    qt/qt_bridge.cpp
    qt/qt_diagnostics.cpp
    qt/qt_e2e.cpp
    qt/live_tree.cpp
    qt/qt_panels.cpp
    qt/theme.cpp
    qt/widgets.cpp
    qt/stream_page.cpp
    qt/stream_settings.cpp
    qt/stream_debug.cpp
    qt/stream_stats.cpp
    qt/stream_fullscreen.cpp
    qt/viewer_menu.cpp
    qt/video_info.cpp
    qt/dialogs.cpp
    qt/source_preview.cpp
    qt/source_tiles.cpp
    qt/context_menu.cpp
    qt/stream_actions.cpp
    qt/stream_tab_label.cpp
    qt/toolbar_actions.cpp
    qt/frame_renderer.cpp)
add_library(relai-qt SHARED ${RELAI_QT_SOURCES})
target_include_directories(relai-qt PRIVATE "${CMAKE_CURRENT_SOURCE_DIR}/qt"
    "${CMAKE_CURRENT_SOURCE_DIR}/helper/cmd/ts3plugin")
target_compile_definitions(relai-qt PRIVATE QT_NO_DEBUG)
target_link_libraries(relai-qt PRIVATE Qt5::Core Qt5::Gui Qt5::Widgets Qt5::Sql user32 gdi32)
relai_set_output_dir(relai-qt "${CMAKE_CURRENT_SOURCE_DIR}/qt/build")

include(CheckCXXSourceCompiles)
check_cxx_source_compiles([=[
#define WIN32_LEAN_AND_MEAN
#define _WIN32_WINNT 0x0A00
#include <windows.h>
#include <audioclientactivationparams.h>
int main() {
    AUDIOCLIENT_ACTIVATION_PARAMS params{};
    params.ActivationType = AUDIOCLIENT_ACTIVATION_TYPE_PROCESS_LOOPBACK;
    return 0;
}
]=] RELAI_SYSTEM_HAS_AUDIOCLIENTACTIVATIONPARAMS)

add_executable(relai-audio plugin/audio/relai-audio.cpp)
if(NOT RELAI_SYSTEM_HAS_AUDIOCLIENTACTIVATIONPARAMS)
    target_include_directories(relai-audio PRIVATE "${CMAKE_CURRENT_SOURCE_DIR}/plugin/audio/compat")
endif()
target_compile_definitions(relai-audio PRIVATE _WIN32_WINNT=0x0A00)
target_link_libraries(relai-audio PRIVATE mmdevapi ole32 advapi32 user32)
relai_enable_asan(relai-audio)
relai_set_output_dir(relai-audio "${CMAKE_CURRENT_SOURCE_DIR}/plugin/audio/build")
add_custom_command(TARGET relai-audio POST_BUILD
    COMMAND ${CMAKE_COMMAND} -E make_directory "${CMAKE_CURRENT_SOURCE_DIR}/helper/bin"
    COMMAND ${CMAKE_COMMAND} -E copy_if_different
        "$<TARGET_FILE:relai-audio>" "${CMAKE_CURRENT_SOURCE_DIR}/helper/bin/relai-audio.exe"
    VERBATIM)

option(RELAI_BUILD_PLUGIN "Compile le plugin TS3 Go (relai.dll)" ON)
if(RELAI_BUILD_PLUGIN)
    find_program(RELAI_GO_EXECUTABLE NAMES go.exe go
        HINTS "${CMAKE_CURRENT_SOURCE_DIR}/tools/go/bin" REQUIRED)
    find_program(RELAI_GCC_EXECUTABLE NAMES gcc.exe gcc
        HINTS "${CMAKE_CURRENT_SOURCE_DIR}/tools/w64devkit/w64devkit/bin"
              "${CMAKE_CURRENT_SOURCE_DIR}/tools/w64devkit/bin" REQUIRED)
    get_filename_component(RELAI_GCC_DIR "${RELAI_GCC_EXECUTABLE}" DIRECTORY)
    file(GLOB_RECURSE RELAI_GO_SOURCES CONFIGURE_DEPENDS
        "${CMAKE_CURRENT_SOURCE_DIR}/helper/cmd/ts3plugin/*.go"
        "${CMAKE_CURRENT_SOURCE_DIR}/helper/internal/*.go"
        "${CMAKE_CURRENT_SOURCE_DIR}/helper/internal/*/*.go")
    file(GLOB RELAI_SDK_HEADERS CONFIGURE_DEPENDS
        "${CMAKE_CURRENT_SOURCE_DIR}/refs/ts3client-pluginsdk/include/*.h"
        "${CMAKE_CURRENT_SOURCE_DIR}/refs/ts3client-pluginsdk/include/teamspeak/*.h")
    set(RELAI_PLUGIN_OUTPUT "${CMAKE_CURRENT_SOURCE_DIR}/plugin/build/relai.dll")
    add_custom_command(
        OUTPUT "${RELAI_PLUGIN_OUTPUT}"
        COMMAND ${CMAKE_COMMAND} -E make_directory "${CMAKE_CURRENT_SOURCE_DIR}/plugin/build"
        COMMAND ${CMAKE_COMMAND} -E env --modify "PATH=path_list_prepend:${RELAI_GCC_DIR}"
            "CGO_ENABLED=1"
            "${RELAI_GO_EXECUTABLE}" build -trimpath -buildmode=c-shared
            "-ldflags=-s -w"
            -o "${RELAI_PLUGIN_OUTPUT}" ./cmd/ts3plugin
        WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}/helper"
        DEPENDS ${RELAI_GO_SOURCES}
            "${CMAKE_CURRENT_SOURCE_DIR}/helper/go.mod"
            "${CMAKE_CURRENT_SOURCE_DIR}/helper/go.sum"
            "${CMAKE_CURRENT_SOURCE_DIR}/helper/cmd/ts3plugin/plugin.c"
            "${CMAKE_CURRENT_SOURCE_DIR}/helper/cmd/ts3plugin/plugin.h"
            ${RELAI_SDK_HEADERS}
        VERBATIM)
    add_custom_target(relai-plugin ALL DEPENDS "${RELAI_PLUGIN_OUTPUT}")

    file(GLOB RELAI_SOUND_ASSETS "${CMAKE_CURRENT_SOURCE_DIR}/assets/*.mp3")
    set(RELAI_DIST_DIR "${CMAKE_CURRENT_SOURCE_DIR}/dist/relai")
    add_custom_target(dist
        COMMAND ${CMAKE_COMMAND} -E rm -rf "${RELAI_DIST_DIR}"
        COMMAND ${CMAKE_COMMAND} -E make_directory "${RELAI_DIST_DIR}/relai"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different "${CMAKE_CURRENT_SOURCE_DIR}/plugin/build/relai.dll" "${RELAI_DIST_DIR}/relai.dll"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different "${CMAKE_CURRENT_SOURCE_DIR}/qt/build/relai-qt.dll" "${RELAI_DIST_DIR}/relai-qt.dll"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different "${CMAKE_CURRENT_SOURCE_DIR}/plugin/audio/build/relai-audio.exe" "${RELAI_DIST_DIR}/relai/relai-audio.exe"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different ${RELAI_SOUND_ASSETS} "${RELAI_DIST_DIR}/relai/"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different "${CMAKE_CURRENT_SOURCE_DIR}/helper/bin/ffmpeg.exe" "${RELAI_DIST_DIR}/relai/ffmpeg.exe"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different "${CMAKE_CURRENT_SOURCE_DIR}/helper/bin/relai-video.dll" "${RELAI_DIST_DIR}/relai/relai-video.dll"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different "${CMAKE_CURRENT_SOURCE_DIR}/packaging/install.bat" "${RELAI_DIST_DIR}/install.bat"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different "${CMAKE_CURRENT_SOURCE_DIR}/packaging/README.txt" "${RELAI_DIST_DIR}/README.txt"
        COMMAND ${CMAKE_COMMAND} -E copy_if_different "${CMAKE_CURRENT_SOURCE_DIR}/LICENSE" "${RELAI_DIST_DIR}/LICENSE.txt"
        DEPENDS relai-qt relai-plugin relai-audio
        COMMENT "Assemblage de dist/relai"
        VERBATIM)
endif()

option(RELAI_BUILD_TESTS "Compile les tests Qt headless et le benchmark C++" ON)
if(RELAI_BUILD_TESTS)
    enable_testing()
    function(relai_add_qt_test target out_name out_dir)
        add_executable(${target} ${ARGN})
        target_include_directories(${target} PRIVATE "${CMAKE_CURRENT_SOURCE_DIR}/qt"
            "${CMAKE_CURRENT_SOURCE_DIR}/helper/cmd/ts3plugin")
        target_compile_definitions(${target} PRIVATE QT_NO_DEBUG)
        target_link_libraries(${target} PRIVATE Qt5::Core Qt5::Gui Qt5::Widgets Qt5::Sql user32 gdi32)
        set_target_properties(${target} PROPERTIES OUTPUT_NAME "${out_name}")
        relai_set_output_dir(${target} "${out_dir}")
        relai_enable_asan(${target})
        if(NOT "${target}" STREQUAL "perf-bench")
            add_test(NAME ${target} COMMAND $<TARGET_FILE:${target}>)
            set_tests_properties(${target} PROPERTIES
                WORKING_DIRECTORY "${CMAKE_CURRENT_SOURCE_DIR}"
                ENVIRONMENT "RELAI_TEST_NO_AUDIO=1;QT_QPA_PLATFORM=offscreen;RELAI_LANGUAGE_CONTRACT=${CMAKE_CURRENT_SOURCE_DIR}/docs/contracts/language-normalization.json")
        endif()
    endfunction()

    relai_add_qt_test(dialog-test dialog_hw_test "${CMAKE_CURRENT_SOURCE_DIR}/qt/build/dialog_test"
        qt/dialogs.cpp qt/source_preview.cpp qt/source_tiles.cpp qt/i18n.cpp qt/i18n.qrc qt/dialog_hw_test.cpp)
    relai_add_qt_test(viewer-test viewer_fullscreen_test "${CMAKE_CURRENT_SOURCE_DIR}/qt/build/viewer_test"
        qt/stream_page.cpp qt/stream_settings.cpp qt/stream_debug.cpp qt/stream_stats.cpp qt/stream_fullscreen.cpp qt/viewer_menu.cpp
        qt/video_info.cpp qt/stream_actions.cpp qt/stream_tab_label.cpp qt/widgets.cpp qt/theme.cpp qt/frame_renderer.cpp qt/i18n.cpp qt/i18n.qrc qt/viewer_fullscreen_test.cpp)
    relai_add_qt_test(context-test context_menu_test "${CMAKE_CURRENT_SOURCE_DIR}/qt/build/context_test"
        qt/context_menu.cpp qt/live_tree.cpp qt/i18n.cpp qt/i18n.qrc qt/context_menu_test.cpp)
    relai_add_qt_test(i18n-test i18n_test "${CMAKE_CURRENT_SOURCE_DIR}/qt/build/i18n_test"
        qt/i18n.cpp qt/i18n.qrc qt/i18n_test.cpp)
    relai_add_qt_test(toolbar-test toolbar_actions_test "${CMAKE_CURRENT_SOURCE_DIR}/qt/build/toolbar_test"
        helper/cmd/ts3plugin/ts3_compat.c
        qt/toolbar_actions.cpp qt/stream_actions.cpp qt/i18n.cpp qt/i18n.qrc qt/toolbar_actions_test.cpp)
    target_compile_definitions(toolbar-test PRIVATE RELAI_TOOLBAR_TEST)
    relai_add_qt_test(perf-bench perf_bench "${CMAKE_CURRENT_SOURCE_DIR}/qt/build"
        qt/perf_bench.cpp qt/frame_renderer.cpp)
endif()
