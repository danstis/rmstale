// Sends one log line to the operating system log: the Windows Application event
// log, or syslog elsewhere. Failures are ignored; logging never stops a run.
#include <stddef.h>
#include <stdint.h>
#include <string.h>

#define RMSTALE_INFO 0
#define RMSTALE_WARNING 1
#define RMSTALE_ERROR 2

#ifdef _WIN32
#include <windows.h>
#pragma comment(lib, "advapi32.lib")

// Registers the "rmstale" event source so Event Viewer can render messages.
// This needs administrator rights the first time and is skipped without them.
static void register_source(void) {
    HKEY key;
    DWORD disposition = 0;
    if (RegCreateKeyExA(HKEY_LOCAL_MACHINE,
                        "SYSTEM\\CurrentControlSet\\Services\\EventLog\\Application\\rmstale",
                        0, NULL, 0, KEY_SET_VALUE, NULL, &key, &disposition) != ERROR_SUCCESS) {
        return;
    }
    if (disposition == REG_CREATED_NEW_KEY) {
        const char *file = "%SystemRoot%\\System32\\EventCreate.exe";
        DWORD custom = 1;
        DWORD types = EVENTLOG_ERROR_TYPE | EVENTLOG_WARNING_TYPE | EVENTLOG_INFORMATION_TYPE;
        RegSetValueExA(key, "CustomSource", 0, REG_DWORD, (const BYTE *)&custom, sizeof custom);
        RegSetValueExA(key, "EventMessageFile", 0, REG_EXPAND_SZ, (const BYTE *)file,
                       (DWORD)strlen(file) + 1);
        RegSetValueExA(key, "TypesSupported", 0, REG_DWORD, (const BYTE *)&types, sizeof types);
    }
    RegCloseKey(key);
}

void rmstale_syslog(int32_t level, const uint8_t *msg, size_t len) {
    static HANDLE source = NULL;
    wchar_t wide[8192];
    int units = 0;
    if (source == NULL) {
        register_source();
        source = RegisterEventSourceW(NULL, L"rmstale");
        if (source == NULL) {
            return;
        }
    }
    if (len > 0) {
        int bytes = len > 8000 ? 8000 : (int)len;
        units = MultiByteToWideChar(CP_UTF8, 0, (const char *)msg, bytes, wide, 8191);
    }
    wide[units] = L'\0';
    LPCWSTR strings[1] = {wide};
    WORD type = EVENTLOG_INFORMATION_TYPE;
    DWORD id = 1;
    if (level == RMSTALE_WARNING) {
        type = EVENTLOG_WARNING_TYPE;
        id = 3;
    } else if (level == RMSTALE_ERROR) {
        type = EVENTLOG_ERROR_TYPE;
        id = 2;
    }
    ReportEventW(source, type, 0, id, NULL, 1, 0, strings, NULL);
}
#else
#include <syslog.h>

void rmstale_syslog(int32_t level, const uint8_t *msg, size_t len) {
    static int opened = 0;
    int priority = LOG_NOTICE;
    if (!opened) {
        openlog("rmstale", LOG_PID, LOG_USER);
        opened = 1;
    }
    if (level == RMSTALE_WARNING) {
        priority = LOG_WARNING;
    } else if (level == RMSTALE_ERROR) {
        priority = LOG_ERR;
    }
    syslog(priority, "%.*s", len > 8000 ? 8000 : (int)len, (const char *)msg);
}
#endif
