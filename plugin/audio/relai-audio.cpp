// relai-audio : capture le son systeme en excluant l'arbre de processus du client
// TeamSpeak (WASAPI process loopback, Windows 10 2004+ / Windows 11), et ecrit
// du PCM s16le stereo 48 kHz sur stdout. Toute la journalisation va sur stderr,
// "RELAI_AUDIO_READY" est emis quand le flux demarre.
#define WIN32_LEAN_AND_MEAN
#define _WIN32_WINNT 0x0A00
#include <windows.h>
#include <mmdeviceapi.h>
#include <mmreg.h>
#include <audioclient.h>
#include <audiopolicy.h>
#include <audioclientactivationparams.h>
#include <endpointvolume.h>
#include <tlhelp32.h>
#include <fcntl.h>
#include <io.h>

#include <atomic>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <memory>
#include <string>
#include <thread>
#include <vector>

namespace {

std::atomic<bool> g_running{true};

class ActivateHandler final : public IActivateAudioInterfaceCompletionHandler {
public:
    HANDLE doneEvent;
    HRESULT activateHr = E_FAIL;
    IAudioClient* client = nullptr;
    IUnknown* ftm = nullptr; // free-threaded marshaler : handler agile obligatoire
    LONG refs = 1;

    explicit ActivateHandler(HANDLE ev) : doneEvent(ev) {
        if (FAILED(CoCreateFreeThreadedMarshaler(static_cast<IActivateAudioInterfaceCompletionHandler*>(this), &ftm)))
            ftm = nullptr;
    }

    ~ActivateHandler() {
        if (ftm)
            ftm->Release();
    }

    HRESULT STDMETHODCALLTYPE QueryInterface(REFIID riid, void** ppv) override {
        if (!ppv)
            return E_POINTER;
        if (riid == __uuidof(IUnknown) || riid == __uuidof(IActivateAudioInterfaceCompletionHandler)) {
            *ppv = static_cast<IActivateAudioInterfaceCompletionHandler*>(this);
            AddRef();
            return S_OK;
        }
        // Windows exige un handler agile (IAgileObject + IMarshal libre), sinon
        // ActivateAudioInterfaceAsync renvoie E_ILLEGAL_METHOD_CALL.
        static const GUID iidAgileObject = {
            0x94ea2b94, 0xe9cc, 0x49e0, {0xc0, 0xff, 0xee, 0x64, 0xca, 0x8f, 0x5b, 0x90}};
        if (riid == iidAgileObject) {
            *ppv = static_cast<IActivateAudioInterfaceCompletionHandler*>(this);
            AddRef();
            return S_OK;
        }
        if (ftm && riid == __uuidof(IMarshal)) {
            return ftm->QueryInterface(riid, ppv);
        }
        *ppv = nullptr;
        return E_NOINTERFACE;
    }

    ULONG STDMETHODCALLTYPE AddRef() override {
        return static_cast<ULONG>(InterlockedIncrement(&refs));
    }

    ULONG STDMETHODCALLTYPE Release() override {
        LONG r = InterlockedDecrement(&refs);
        if (r == 0)
            delete this;
        return static_cast<ULONG>(r);
    }

    HRESULT STDMETHODCALLTYPE ActivateCompleted(IActivateAudioInterfaceAsyncOperation* op) override {
        HRESULT hr = E_FAIL;
        IUnknown* unk = nullptr;
        HRESULT hrOp = op ? op->GetActivateResult(&hr, &unk) : E_FAIL;
        if (SUCCEEDED(hrOp) && SUCCEEDED(hr) && unk) {
            unk->QueryInterface(__uuidof(IAudioClient), reinterpret_cast<void**>(&client));
            unk->Release();
        }
        activateHr = client ? S_OK : (FAILED(hr) ? hr : hrOp);
        SetEvent(doneEvent);
        return S_OK;
    }
};

DWORD findProcessByName(const wchar_t* name) {
    HANDLE snap = CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS, 0);
    if (snap == INVALID_HANDLE_VALUE)
        return 0;
    PROCESSENTRY32W pe{};
    pe.dwSize = sizeof(pe);
    DWORD found = 0;
    if (Process32FirstW(snap, &pe)) {
        do {
            if (_wcsicmp(pe.szExeFile, name) == 0 && pe.th32ProcessID != GetCurrentProcessId()) {
                found = pe.th32ProcessID;
                break;
            }
        } while (Process32NextW(snap, &pe));
    }
    CloseHandle(snap);
    return found;
}

std::wstring processBaseName(DWORD pid) {
    HANDLE h = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, FALSE, pid);
    if (!h)
        return L"";
    wchar_t path[1024];
    DWORD n = 1024;
    std::wstring name;
    if (QueryFullProcessImageNameW(h, 0, path, &n)) {
        std::wstring full(path, n);
        size_t slash = full.find_last_of(L"\\/");
        name = slash == std::wstring::npos ? full : full.substr(slash + 1);
        size_t dot = name.find_last_of(L'.');
        if (dot != std::wstring::npos)
            name = name.substr(0, dot);
    }
    CloseHandle(h);
    return name;
}

int listAudioApps() {
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    if (FAILED(hr))
        return 1;
    IMMDeviceEnumerator* en = nullptr;
    hr = CoCreateInstance(__uuidof(MMDeviceEnumerator), nullptr, CLSCTX_ALL, __uuidof(IMMDeviceEnumerator),
                          reinterpret_cast<void**>(&en));
    if (FAILED(hr) || !en) {
        CoUninitialize();
        return 1;
    }
    IMMDevice* dev = nullptr;
    hr = en->GetDefaultAudioEndpoint(eRender, eConsole, &dev);
    IAudioSessionManager2* mgr = nullptr;
    if (SUCCEEDED(hr) && dev) {
        hr = dev->Activate(__uuidof(IAudioSessionManager2), CLSCTX_ALL, nullptr, reinterpret_cast<void**>(&mgr));
    }
    IAudioSessionEnumerator* sessions = nullptr;
    int count = 0;
    if (SUCCEEDED(hr) && mgr) {
        hr = mgr->GetSessionEnumerator(&sessions);
        if (SUCCEEDED(hr) && sessions)
            sessions->GetCount(&count);
    }
    std::vector<std::wstring> seen;
    for (int i = 0; i < count; ++i) {
        IAudioSessionControl* ctl = nullptr;
        if (!sessions || FAILED(sessions->GetSession(i, &ctl)) || !ctl)
            continue;
        IAudioSessionControl2* ctl2 = nullptr;
        if (SUCCEEDED(ctl->QueryInterface(__uuidof(IAudioSessionControl2), reinterpret_cast<void**>(&ctl2))) && ctl2) {
            DWORD pid = 0;
            if (SUCCEEDED(ctl2->GetProcessId(&pid)) && pid != 0 && pid != GetCurrentProcessId()) {
                std::wstring name = processBaseName(pid);
                if (!name.empty()) {
                    bool dup = false;
                    for (const auto& s : seen)
                        if (!_wcsicmp(s.c_str(), name.c_str())) {
                            dup = true;
                            break;
                        }
                    if (!dup) {
                        seen.push_back(name);
                        char nameUtf8[512];
                        int n = WideCharToMultiByte(CP_UTF8, 0, name.c_str(), -1, nameUtf8, sizeof(nameUtf8), nullptr,
                                                    nullptr);
                        if (n > 0) {
                            // Le nom est en hex UTF-8 pour rester simple a parser cote Go.
                            std::fprintf(stdout, "RELAI_AUDIO_APP pid=%lu name=", static_cast<unsigned long>(pid));
                            for (int k = 0; nameUtf8[k]; ++k)
                                std::fprintf(stdout, "%02x", static_cast<unsigned char>(nameUtf8[k]));
                            std::fputc('\n', stdout);
                        }
                    }
                }
            }
            ctl2->Release();
        }
        ctl->Release();
    }
    if (sessions)
        sessions->Release();
    if (mgr)
        mgr->Release();
    if (dev)
        dev->Release();
    if (en)
        en->Release();
    CoUninitialize();
    return 0;
}

void logLine(const char* fmt, ...) {
    va_list args;
    va_start(args, fmt);
    std::vfprintf(stderr, fmt, args);
    va_end(args);
    std::fputc('\n', stderr);
    std::fflush(stderr);
}

double pcmRms(const std::vector<unsigned char>& pcm) {
    const size_t samples = pcm.size() / 2;
    if (samples == 0)
        return 0.0;
    double sum = 0.0;
    for (size_t i = 0; i < samples; ++i) {
        int16_t v =
            static_cast<int16_t>(static_cast<uint16_t>(pcm[i * 2]) | (static_cast<uint16_t>(pcm[i * 2 + 1]) << 8));
        sum += static_cast<double>(v) * static_cast<double>(v);
    }
    return std::sqrt(sum / static_cast<double>(samples));
}

int runSelfTestPCM(DWORD durationMs) {
    if (durationMs == 0)
        durationMs = 200;
    if (_setmode(_fileno(stdout), _O_BINARY) == -1) {
        logLine("RELAI_AUDIO_ERROR setmode stdout");
        return 1;
    }
    const uint64_t totalFrames = static_cast<uint64_t>(durationMs) * 48000 / 1000;
    const int16_t amplitude = 6000;
    std::vector<unsigned char> chunk;
    chunk.reserve(4096 * 4);
    double sumSq = 0.0;
    uint64_t samples = 0;
    for (uint64_t i = 0; i < totalFrames; ++i) {
        const double phase = 2.0 * 3.14159265358979323846 * 440.0 * static_cast<double>(i) / 48000.0;
        const int16_t v = static_cast<int16_t>(amplitude * std::sin(phase));
        const unsigned char lo = static_cast<unsigned char>(v & 0xff);
        const unsigned char hi = static_cast<unsigned char>((static_cast<uint16_t>(v) >> 8) & 0xff);
        chunk.push_back(lo);
        chunk.push_back(hi);
        chunk.push_back(lo);
        chunk.push_back(hi);
        sumSq += static_cast<double>(v) * static_cast<double>(v) * 2.0;
        samples += 2;
        if (chunk.size() >= 4096 * 4) {
            if (std::fwrite(chunk.data(), 1, chunk.size(), stdout) != chunk.size())
                return 1;
            chunk.clear();
        }
    }
    if (!chunk.empty() && std::fwrite(chunk.data(), 1, chunk.size(), stdout) != chunk.size())
        return 1;
    std::fflush(stdout);
    const double rms = samples ? std::sqrt(sumSq / static_cast<double>(samples)) : 0.0;
    logLine("RELAI_AUDIO_SELFTEST_PCM frames=%llu bytes=%llu rms=%.1f", static_cast<unsigned long long>(totalFrames),
            static_cast<unsigned long long>(totalFrames * 4), rms);
    return 0;
}

int runTonePlayer(DWORD durationMs, double frequency, int amplitude, const std::atomic<bool>* stop = nullptr) {
    if (durationMs == 0)
        durationMs = 800;
    if (frequency <= 0.0)
        frequency = 440.0;
    if (amplitude < 0)
        amplitude = 0;
    if (amplitude > 32000)
        amplitude = 32000;
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    if (FAILED(hr))
        return 1;
    struct CoGuard {
        ~CoGuard() {
            CoUninitialize();
        }
    } coGuard;
    IMMDeviceEnumerator* en = nullptr;
    hr = CoCreateInstance(__uuidof(MMDeviceEnumerator), nullptr, CLSCTX_ALL, __uuidof(IMMDeviceEnumerator),
                          reinterpret_cast<void**>(&en));
    if (FAILED(hr) || !en) {
        logLine("RELAI_AUDIO_TONE_ERROR enumerator 0x%08lx", static_cast<unsigned long>(hr));
        return 2;
    }
    IMMDevice* dev = nullptr;
    hr = en->GetDefaultAudioEndpoint(eRender, eConsole, &dev);
    en->Release();
    if (FAILED(hr) || !dev) {
        logLine("RELAI_AUDIO_TONE_ERROR endpoint 0x%08lx", static_cast<unsigned long>(hr));
        return 3;
    }
    IAudioClient* client = nullptr;
    hr = dev->Activate(__uuidof(IAudioClient), CLSCTX_ALL, nullptr, reinterpret_cast<void**>(&client));
    dev->Release();
    if (FAILED(hr) || !client) {
        logLine("RELAI_AUDIO_TONE_ERROR activate 0x%08lx", static_cast<unsigned long>(hr));
        return 4;
    }
    WAVEFORMATEX fmt{};
    fmt.wFormatTag = WAVE_FORMAT_PCM;
    fmt.nChannels = 2;
    fmt.nSamplesPerSec = 48000;
    fmt.wBitsPerSample = 16;
    fmt.nBlockAlign = 4;
    fmt.nAvgBytesPerSec = 192000;
    hr = client->Initialize(AUDCLNT_SHAREMODE_SHARED, 0, 1000000, 0, &fmt, nullptr);
    if (FAILED(hr)) {
        logLine("RELAI_AUDIO_TONE_ERROR initialize 0x%08lx", static_cast<unsigned long>(hr));
        client->Release();
        return 5;
    }
    IAudioRenderClient* render = nullptr;
    hr = client->GetService(__uuidof(IAudioRenderClient), reinterpret_cast<void**>(&render));
    if (FAILED(hr) || !render) {
        logLine("RELAI_AUDIO_TONE_ERROR render 0x%08lx", static_cast<unsigned long>(hr));
        client->Release();
        return 6;
    }
    UINT32 bufferFrames = 0;
    if (FAILED(client->GetBufferSize(&bufferFrames)) || bufferFrames == 0) {
        render->Release();
        client->Release();
        return 7;
    }
    hr = client->Start();
    if (FAILED(hr)) {
        logLine("RELAI_AUDIO_TONE_ERROR start 0x%08lx", static_cast<unsigned long>(hr));
        render->Release();
        client->Release();
        return 8;
    }
    const uint64_t totalFrames = static_cast<uint64_t>(durationMs) * 48000 / 1000;
    uint64_t written = 0;
    const ULONGLONG started = GetTickCount64();
    while (written < totalFrames) {
        if (stop && stop->load()) {
            client->Stop();
            render->Release();
            client->Release();
            return 0;
        }
        UINT32 padding = 0;
        if (FAILED(client->GetCurrentPadding(&padding))) {
            hr = E_FAIL;
            break;
        }
        const UINT32 avail = bufferFrames > padding ? bufferFrames - padding : 0;
        const uint64_t remaining = totalFrames - written;
        const UINT32 count = static_cast<UINT32>(avail < remaining ? avail : remaining);
        if (count > 0) {
            BYTE* data = nullptr;
            hr = render->GetBuffer(count, &data);
            if (FAILED(hr) || !data)
                break;
            for (UINT32 i = 0; i < count; ++i) {
                const double phase =
                    2.0 * 3.14159265358979323846 * frequency * static_cast<double>(written + i) / 48000.0;
                const int16_t v = static_cast<int16_t>(amplitude * std::sin(phase));
                int16_t* dst = reinterpret_cast<int16_t*>(data + i * 4);
                dst[0] = v;
                dst[1] = v;
            }
            hr = render->ReleaseBuffer(count, 0);
            if (FAILED(hr))
                break;
            written += count;
        }
        Sleep(5);
        if (GetTickCount64() - started > static_cast<ULONGLONG>(durationMs) + 2000) {
            hr = E_FAIL;
            break;
        }
    }
    client->Stop();
    render->Release();
    client->Release();
    if (FAILED(hr) || written < totalFrames) {
        logLine("RELAI_AUDIO_TONE_ERROR play hr=0x%08lx frames=%llu/%llu", static_cast<unsigned long>(hr),
                static_cast<unsigned long long>(written), static_cast<unsigned long long>(totalFrames));
        return 9;
    }
    return 0;
}

bool captureProcessLoopbackPCM(DWORD targetPid, bool includeMode, DWORD durationMs, std::vector<unsigned char>& pcm,
                               std::wstring& err) {
    if (durationMs == 0)
        durationMs = 500;
    AUDIOCLIENT_ACTIVATION_PARAMS params{};
    params.ActivationType = AUDIOCLIENT_ACTIVATION_TYPE_PROCESS_LOOPBACK;
    params.ProcessLoopbackParams.TargetProcessId = targetPid;
    params.ProcessLoopbackParams.ProcessLoopbackMode = includeMode ? PROCESS_LOOPBACK_MODE_INCLUDE_TARGET_PROCESS_TREE
                                                                   : PROCESS_LOOPBACK_MODE_EXCLUDE_TARGET_PROCESS_TREE;
    PROPVARIANT pv;
    PropVariantInit(&pv);
    pv.vt = VT_BLOB;
    pv.blob.cbSize = sizeof(params);
    pv.blob.pBlobData = reinterpret_cast<BYTE*>(&params);
    HANDLE completionEvent = CreateEventW(nullptr, FALSE, FALSE, nullptr);
    if (!completionEvent) {
        err = L"CreateEvent";
        return false;
    }
    auto* handler = new ActivateHandler(completionEvent);
    IActivateAudioInterfaceAsyncOperation* op = nullptr;
    HRESULT hr =
        ActivateAudioInterfaceAsync(VIRTUAL_AUDIO_DEVICE_PROCESS_LOOPBACK, __uuidof(IAudioClient), &pv, handler, &op);
    IAudioClient* client = nullptr;
    if (SUCCEEDED(hr)) {
        DWORD wait = WaitForSingleObject(completionEvent, 5000);
        if (wait == WAIT_OBJECT_0) {
            if (SUCCEEDED(handler->activateHr) && handler->client) {
                client = handler->client;
                client->AddRef();
            } else {
                hr = handler->activateHr;
            }
        } else {
            hr = E_FAIL;
        }
    }
    if (op)
        op->Release();
    handler->Release();
    CloseHandle(completionEvent);
    if (!client) {
        wchar_t buf[128];
        swprintf(buf, 128, L"activation loopback 0x%08lx", static_cast<unsigned long>(hr));
        err = buf;
        return false;
    }
    WAVEFORMATEX fmt{};
    fmt.wFormatTag = WAVE_FORMAT_PCM;
    fmt.nChannels = 2;
    fmt.nSamplesPerSec = 48000;
    fmt.wBitsPerSample = 16;
    fmt.nBlockAlign = 4;
    fmt.nAvgBytesPerSec = 192000;
    hr = client->Initialize(AUDCLNT_SHAREMODE_SHARED, AUDCLNT_STREAMFLAGS_LOOPBACK | AUDCLNT_STREAMFLAGS_EVENTCALLBACK,
                            200000, 0, &fmt, nullptr);
    if (FAILED(hr)) {
        client->Release();
        wchar_t buf[128];
        swprintf(buf, 128, L"Initialize 0x%08lx", static_cast<unsigned long>(hr));
        err = buf;
        return false;
    }
    HANDLE audioEvent = CreateEventW(nullptr, FALSE, FALSE, nullptr);
    if (!audioEvent) {
        client->Release();
        err = L"CreateEvent";
        return false;
    }
    hr = client->SetEventHandle(audioEvent);
    IAudioCaptureClient* capture = nullptr;
    if (SUCCEEDED(hr))
        hr = client->GetService(__uuidof(IAudioCaptureClient), reinterpret_cast<void**>(&capture));
    if (FAILED(hr) || !capture) {
        CloseHandle(audioEvent);
        client->Release();
        wchar_t buf[128];
        swprintf(buf, 128, L"GetService 0x%08lx", static_cast<unsigned long>(hr));
        err = buf;
        return false;
    }
    hr = client->Start();
    if (FAILED(hr)) {
        capture->Release();
        CloseHandle(audioEvent);
        client->Release();
        wchar_t buf[128];
        swprintf(buf, 128, L"Start 0x%08lx", static_cast<unsigned long>(hr));
        err = buf;
        return false;
    }
    const ULONGLONG started = GetTickCount64();
    bool ok = true;
    while (GetTickCount64() - started < durationMs) {
        DWORD wait = WaitForSingleObject(audioEvent, 50);
        if (wait == WAIT_TIMEOUT)
            continue;
        if (wait != WAIT_OBJECT_0) {
            ok = false;
            break;
        }
        UINT32 packetFrames = 0;
        while (SUCCEEDED(capture->GetNextPacketSize(&packetFrames)) && packetFrames > 0) {
            BYTE* data = nullptr;
            UINT32 frames = 0;
            DWORD flags = 0;
            hr = capture->GetBuffer(&data, &frames, &flags, nullptr, nullptr);
            if (FAILED(hr)) {
                ok = false;
                break;
            }
            if (frames > 0) {
                const size_t bytes = static_cast<size_t>(frames) * fmt.nBlockAlign;
                if (flags & AUDCLNT_BUFFERFLAGS_SILENT) {
                    pcm.insert(pcm.end(), bytes, 0);
                } else {
                    pcm.insert(pcm.end(), data, data + bytes);
                }
            }
            capture->ReleaseBuffer(frames);
        }
        if (!ok)
            break;
    }
    client->Stop();
    capture->Release();
    client->Release();
    CloseHandle(audioEvent);
    return ok;
}

struct EndpointMuteGuard {
    IAudioEndpointVolume* volume = nullptr;
    BOOL previous = FALSE;
    bool muted = false;

    bool muteDefaultEndpoint(std::wstring& err) {
        IMMDeviceEnumerator* en = nullptr;
        HRESULT hr = CoCreateInstance(__uuidof(MMDeviceEnumerator), nullptr, CLSCTX_ALL, __uuidof(IMMDeviceEnumerator),
                                      reinterpret_cast<void**>(&en));
        if (FAILED(hr) || !en) {
            err = L"enumerator";
            return false;
        }
        IMMDevice* dev = nullptr;
        hr = en->GetDefaultAudioEndpoint(eRender, eConsole, &dev);
        en->Release();
        if (FAILED(hr) || !dev) {
            err = L"endpoint absent";
            return false;
        }
        hr = dev->Activate(__uuidof(IAudioEndpointVolume), CLSCTX_ALL, nullptr, reinterpret_cast<void**>(&volume));
        dev->Release();
        if (FAILED(hr) || !volume) {
            err = L"endpoint volume";
            return false;
        }
        if (FAILED(volume->GetMute(&previous))) {
            err = L"GetMute";
            return false;
        }
        if (FAILED(volume->SetMute(TRUE, nullptr))) {
            err = L"SetMute";
            return false;
        }
        BOOL now = FALSE;
        if (FAILED(volume->GetMute(&now)) || !now) {
            err = L"mute non applique";
            return false;
        }
        muted = true;
        return true;
    }

    ~EndpointMuteGuard() {
        if (volume) {
            if (muted)
                volume->SetMute(previous, nullptr);
            volume->Release();
        }
    }
};

bool spawnToneChild(DWORD durationMs, PROCESS_INFORMATION& pi, std::wstring& err) {
    wchar_t exe[1024];
    DWORD n = GetModuleFileNameW(nullptr, exe, 1024);
    if (n == 0 || n >= 1024) {
        err = L"GetModuleFileName";
        return false;
    }
    std::wstring cmd = L"\"";
    cmd += exe;
    cmd += L"\" --tone-player --duration-ms ";
    cmd += std::to_wstring(durationMs);
    cmd += L" --frequency 440 --amplitude 12000";
    std::vector<wchar_t> mutableCmd(cmd.begin(), cmd.end());
    mutableCmd.push_back(0);
    STARTUPINFOW si{};
    si.cb = sizeof(si);
    si.dwFlags = STARTF_USESHOWWINDOW;
    si.wShowWindow = SW_HIDE;
    if (!CreateProcessW(exe, mutableCmd.data(), nullptr, nullptr, FALSE, CREATE_NO_WINDOW, nullptr, nullptr, &si,
                        &pi)) {
        err = L"CreateProcess";
        return false;
    }
    return true;
}

void waitToneChild(PROCESS_INFORMATION& pi, DWORD timeoutMs) {
    if (!pi.hProcess)
        return;
    if (WaitForSingleObject(pi.hProcess, timeoutMs) == WAIT_TIMEOUT) {
        TerminateProcess(pi.hProcess, 1);
        WaitForSingleObject(pi.hProcess, 1000);
    }
    CloseHandle(pi.hThread);
    CloseHandle(pi.hProcess);
    pi = PROCESS_INFORMATION{};
}

int runSelfTestLoopback(DWORD durationMs) {
    if (durationMs == 0)
        durationMs = 400;
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    if (FAILED(hr))
        return 1;
    int rc = 1;
    {
        EndpointMuteGuard mute;
        std::wstring err;
        if (!mute.muteDefaultEndpoint(err)) {
            logLine("RELAI_AUDIO_SELFTEST_ERROR mute: %ls", err.c_str());
        } else {
            PROCESS_INFORMATION pi{};
            std::vector<unsigned char> pcmIn;
            std::vector<unsigned char> pcmEx;
            double rmsIn = 0.0;
            double rmsEx = 0.0;
            bool okIn = false;
            bool okEx = false;
            if (spawnToneChild(900, pi, err)) {
                Sleep(150);
                okIn = captureProcessLoopbackPCM(pi.dwProcessId, true, durationMs, pcmIn, err);
                waitToneChild(pi, 1500);
                rmsIn = pcmRms(pcmIn);
            } else {
                logLine("RELAI_AUDIO_SELFTEST_ERROR tone include: %ls", err.c_str());
            }
            if (spawnToneChild(900, pi, err)) {
                Sleep(150);
                okEx = captureProcessLoopbackPCM(GetCurrentProcessId(), false, durationMs, pcmEx, err);
                waitToneChild(pi, 1500);
                rmsEx = pcmRms(pcmEx);
            } else {
                logLine("RELAI_AUDIO_SELFTEST_ERROR tone exclude: %ls", err.c_str());
            }
            logLine("RELAI_AUDIO_SELFTEST_LOOPBACK pcm_in=%zu rms_in=%.1f pcm_ex=%zu rms_ex=%.1f err=%ls", pcmIn.size(),
                    rmsIn, pcmEx.size(), rmsEx, err.c_str());
            const bool includeOk = okIn && pcmIn.size() >= 48000 && rmsIn >= 500.0;
            const bool excludeOk = okEx && rmsEx < 100.0 && rmsEx * 8.0 < rmsIn;
            if (includeOk && excludeOk)
                rc = 0;
            else
                logLine("RELAI_AUDIO_SELFTEST_FAIL include_ok=%d exclude_ok=%d", includeOk ? 1 : 0, excludeOk ? 1 : 0);
        }
    }
    CoUninitialize();
    return rc;
}

template <typename Fn> void onStdinClosed(Fn onClosed) {
    std::thread([onClosed]() {
        char buf[64];
        while (std::fread(buf, 1, sizeof(buf), stdin) > 0) {
        }
        onClosed();
    }).detach();
}

int runSelfTestMute(DWORD durationMs, bool exitOnStdinEof) {
    if (durationMs == 0)
        durationMs = 10000;
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    if (FAILED(hr))
        return 1;
    int rc = 1;
    {
        EndpointMuteGuard mute;
        std::wstring err;
        if (!mute.muteDefaultEndpoint(err)) {
            logLine("RELAI_AUDIO_SELFTEST_ERROR mute: %ls", err.c_str());
        } else {
            logLine("RELAI_AUDIO_SELFTEST_MUTE_READY");
            auto stop = std::make_shared<std::atomic<bool>>(false);
            if (exitOnStdinEof)
                onStdinClosed([stop]() { stop->store(true); });
            const ULONGLONG started = GetTickCount64();
            while (!stop->load() && GetTickCount64() - started < durationMs)
                Sleep(20);
            rc = 0;
        }
    }
    CoUninitialize();
    return rc;
}

int runGuardedTone(DWORD durationMs, double frequency, int amplitude, bool exitOnStdinEof) {
    if (durationMs == 0)
        durationMs = 2000;
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    if (FAILED(hr))
        return 1;
    int rc = 1;
    {
        EndpointMuteGuard mute;
        std::wstring err;
        if (!mute.muteDefaultEndpoint(err)) {
            logLine("RELAI_AUDIO_SELFTEST_ERROR mute: %ls", err.c_str());
        } else {
            logLine("RELAI_AUDIO_SELFTEST_TONE_READY");
            auto stop = std::make_shared<std::atomic<bool>>(false);
            if (exitOnStdinEof)
                onStdinClosed([stop]() { stop->store(true); });
            rc = runTonePlayer(durationMs, frequency, amplitude, stop.get());
        }
    }
    CoUninitialize();
    return rc;
}

struct AudioOptions {
    std::vector<std::wstring> excludeNames;
    std::vector<std::wstring> includeNames;
    DWORD excludePid = 0;
    DWORD includePid = 0;
    DWORD fallbackPid = 0;
    DWORD durationMs = 0;
    bool exitOnStdinEof = false;
    bool includeMode = false;
    bool listApps = false;
    bool selfTestPCM = false;
    bool selfTestLoopback = false;
    bool selfTestMute = false;
    bool selfTestTone = false;
    bool tonePlayer = false;
    double toneFrequency = 440.0;
    int toneAmplitude = 12000;
};

AudioOptions parseAudioOptions(int argc, wchar_t** argv) {
    AudioOptions opts;
    for (int i = 1; i < argc; ++i) {
        std::wstring arg = argv[i];
        auto next = [&](DWORD* out) -> bool {
            if (i + 1 >= argc)
                return false;
            *out = static_cast<DWORD>(_wtoi(argv[++i]));
            return true;
        };
        if (arg == L"--list-apps")
            opts.listApps = true;
        else if (arg == L"--self-test-pcm")
            opts.selfTestPCM = true;
        else if (arg == L"--self-test-loopback")
            opts.selfTestLoopback = true;
        else if (arg == L"--self-test-mute")
            opts.selfTestMute = true;
        else if (arg == L"--self-test-tone")
            opts.selfTestTone = true;
        else if (arg == L"--tone-player")
            opts.tonePlayer = true;
        else if (arg == L"--frequency" && i + 1 < argc)
            opts.toneFrequency = _wtof(argv[++i]);
        else if (arg == L"--amplitude" && i + 1 < argc)
            opts.toneAmplitude = _wtoi(argv[++i]);
        else if (arg == L"--include-process" && i + 1 < argc) {
            opts.includeNames.emplace_back(argv[++i]);
            opts.includeMode = true;
        } else if (arg == L"--include-pid") {
            next(&opts.includePid);
            opts.includeMode = true;
        } else if (arg == L"--exclude-process" && i + 1 < argc)
            opts.excludeNames.emplace_back(argv[++i]);
        else if (arg == L"--exclude-pid")
            next(&opts.excludePid);
        else if (arg == L"--fallback-pid")
            next(&opts.fallbackPid);
        else if (arg == L"--duration-ms")
            next(&opts.durationMs);
        else if (arg == L"--exit-on-stdin-eof")
            opts.exitOnStdinEof = true;
    }
    return opts;
}

int runProcessLoopbackCapture(DWORD targetPid, bool includeMode, DWORD durationMs) {
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    if (FAILED(hr)) {
        logLine("RELAI_AUDIO_ERROR CoInitializeEx 0x%08lx", static_cast<unsigned long>(hr));
        return 3;
    }

    AUDIOCLIENT_ACTIVATION_PARAMS params{};
    params.ActivationType = AUDIOCLIENT_ACTIVATION_TYPE_PROCESS_LOOPBACK;
    params.ProcessLoopbackParams.TargetProcessId = targetPid;
    params.ProcessLoopbackParams.ProcessLoopbackMode = includeMode ? PROCESS_LOOPBACK_MODE_INCLUDE_TARGET_PROCESS_TREE
                                                                   : PROCESS_LOOPBACK_MODE_EXCLUDE_TARGET_PROCESS_TREE;
    PROPVARIANT pv;
    PropVariantInit(&pv);
    pv.vt = VT_BLOB;
    pv.blob.cbSize = sizeof(params);
    pv.blob.pBlobData = reinterpret_cast<BYTE*>(&params);
    HANDLE completionEvent = CreateEventW(nullptr, FALSE, FALSE, nullptr);
    if (!completionEvent) {
        logLine("RELAI_AUDIO_ERROR CreateEvent");
        CoUninitialize();
        return 3;
    }
    auto* handler = new ActivateHandler(completionEvent);
    IActivateAudioInterfaceAsyncOperation* op = nullptr;
    hr = ActivateAudioInterfaceAsync(VIRTUAL_AUDIO_DEVICE_PROCESS_LOOPBACK, __uuidof(IAudioClient), &pv, handler, &op);
    IAudioClient* client = nullptr;
    if (SUCCEEDED(hr)) {
        DWORD wait = WaitForSingleObject(completionEvent, 5000);
        if (wait == WAIT_OBJECT_0) {
            if (SUCCEEDED(handler->activateHr) && handler->client) {
                client = handler->client;
                client->AddRef();
            } else {
                hr = handler->activateHr;
            }
        } else {
            hr = E_FAIL;
            logLine("RELAI_AUDIO_ERROR delai activation");
        }
    }
    if (op)
        op->Release();
    handler->Release();
    CloseHandle(completionEvent);
    if (!client) {
        logLine("RELAI_AUDIO_ERROR activation loopback 0x%08lx", static_cast<unsigned long>(hr));
        CoUninitialize();
        return 4;
    }
    WAVEFORMATEX fmt{};
    fmt.wFormatTag = WAVE_FORMAT_PCM;
    fmt.nChannels = 2;
    fmt.nSamplesPerSec = 48000;
    fmt.wBitsPerSample = 16;
    fmt.nBlockAlign = static_cast<WORD>(fmt.nChannels * fmt.wBitsPerSample / 8);
    fmt.nAvgBytesPerSec = fmt.nSamplesPerSec * fmt.nBlockAlign;
    fmt.cbSize = 0;

    // 20 ms de tampon, evenements separement.
    hr = client->Initialize(AUDCLNT_SHAREMODE_SHARED, AUDCLNT_STREAMFLAGS_LOOPBACK | AUDCLNT_STREAMFLAGS_EVENTCALLBACK,
                            200000, 0, &fmt, nullptr);
    if (FAILED(hr)) {
        logLine("RELAI_AUDIO_ERROR Initialize 0x%08lx", static_cast<unsigned long>(hr));
        client->Release();
        CoUninitialize();
        return 5;
    }
    HANDLE audioEvent = CreateEventW(nullptr, FALSE, FALSE, nullptr);
    if (!audioEvent) {
        logLine("RELAI_AUDIO_ERROR CreateEvent");
        client->Release();
        CoUninitialize();
        return 6;
    }
    hr = client->SetEventHandle(audioEvent);
    IAudioCaptureClient* capture = nullptr;
    if (SUCCEEDED(hr))
        hr = client->GetService(__uuidof(IAudioCaptureClient), reinterpret_cast<void**>(&capture));
    if (FAILED(hr) || !capture) {
        logLine("RELAI_AUDIO_ERROR capture client 0x%08lx", static_cast<unsigned long>(hr));
        CloseHandle(audioEvent);
        client->Release();
        CoUninitialize();
        return 6;
    }

    if (_setmode(_fileno(stdout), _O_BINARY) == -1) {
        logLine("RELAI_AUDIO_ERROR setmode stdout");
        capture->Release();
        CloseHandle(audioEvent);
        client->Release();
        CoUninitialize();
        return 8;
    }
    hr = client->Start();
    if (FAILED(hr)) {
        logLine("RELAI_AUDIO_ERROR Start 0x%08lx", static_cast<unsigned long>(hr));
        capture->Release();
        client->Release();
        CloseHandle(audioEvent);
        CoUninitialize();
        return 7;
    }

    logLine("RELAI_AUDIO_READY");
    const ULONGLONG started = GetTickCount64();
    unsigned long long writtenBytes = 0;
    std::vector<unsigned char> silence;

    while (g_running) {
        if (durationMs > 0 && GetTickCount64() - started >= durationMs)
            break;
        DWORD wait = WaitForSingleObject(audioEvent, 200);
        if (wait == WAIT_TIMEOUT)
            continue;
        if (wait != WAIT_OBJECT_0)
            break;

        UINT32 packetFrames = 0;
        while (g_running && SUCCEEDED(capture->GetNextPacketSize(&packetFrames)) && packetFrames > 0) {
            BYTE* data = nullptr;
            UINT32 frames = 0;
            DWORD flags = 0;
            hr = capture->GetBuffer(&data, &frames, &flags, nullptr, nullptr);
            if (FAILED(hr))
                break;
            if (frames > 0) {
                const UINT32 bytes = frames * fmt.nBlockAlign;
                const void* src = data;
                if (flags & AUDCLNT_BUFFERFLAGS_SILENT) {
                    if (silence.size() < bytes)
                        silence.assign(bytes, 0);
                    src = silence.data();
                }
                if (std::fwrite(src, 1, bytes, stdout) != bytes) {
                    capture->ReleaseBuffer(frames);
                    g_running = false;
                    break;
                }
                writtenBytes += bytes;
            }
            capture->ReleaseBuffer(frames);
        }
        std::fflush(stdout);
    }

    client->Stop();
    logLine("RELAI_AUDIO_DONE bytes=%llu", writtenBytes);
    capture->Release();
    client->Release();
    CloseHandle(audioEvent);
    CoUninitialize();
    return 0;
}

int dispatchAudioOptions(const AudioOptions& opts) {
    if (opts.selfTestPCM)
        return runSelfTestPCM(opts.durationMs);
    if (opts.tonePlayer)
        return runTonePlayer(opts.durationMs, opts.toneFrequency, opts.toneAmplitude);
    if (opts.selfTestLoopback)
        return runSelfTestLoopback(opts.durationMs);
    if (opts.selfTestMute)
        return runSelfTestMute(opts.durationMs, opts.exitOnStdinEof);
    if (opts.selfTestTone)
        return runGuardedTone(opts.durationMs, opts.toneFrequency, opts.toneAmplitude, opts.exitOnStdinEof);
    if (opts.listApps)
        return listAudioApps();
    DWORD targetPid = opts.includeMode ? opts.includePid : opts.excludePid;
    const char* via = "explicit";
    if (targetPid == 0) {
        const auto& names = opts.includeMode ? opts.includeNames : opts.excludeNames;
        for (const auto& name : names) {
            DWORD pid = findProcessByName(name.c_str());
            if (pid != 0) {
                targetPid = pid;
                via = "process-name";
                break;
            }
        }
    }
    if (targetPid == 0 && !opts.includeMode && opts.fallbackPid != 0) {
        targetPid = opts.fallbackPid;
        via = "fallback";
    }
    if (targetPid == 0) {
        logLine(opts.includeMode ? "RELAI_AUDIO_ERROR aucun processus a inclure"
                                 : "RELAI_AUDIO_ERROR aucun processus a exclure");
        return 2;
    }
    if (targetPid == GetCurrentProcessId()) {
        logLine("RELAI_AUDIO_ERROR pid cible = pid courant");
        return 2;
    }
    logLine("RELAI_AUDIO_TARGET pid=%lu via=%s mode=%s", static_cast<unsigned long>(targetPid), via,
            opts.includeMode ? "include" : "exclude");

    if (opts.exitOnStdinEof)
        onStdinClosed([]() {
            g_running = false;
            ExitProcess(0);
        });
    return runProcessLoopbackCapture(targetPid, opts.includeMode, opts.durationMs);
}
} // namespace

int wmain(int argc, wchar_t** argv) {
    return dispatchAudioOptions(parseAudioOptions(argc, argv));
}
