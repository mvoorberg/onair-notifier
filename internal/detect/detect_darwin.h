// Plain C declarations shared by detect_darwin.go and detect_darwin.m.
#ifndef ONAIR_DETECT_DARWIN_H
#define ONAIR_DETECT_DARWIN_H

enum { ONAIR_MIC = 0, ONAIR_CAMERA = 1 };
enum { ONAIR_INITIAL = 0, ONAIR_LISTENER = 1, ONAIR_POLL = 2, ONAIR_REMOVED = 3 };

// Starts watching every microphone and camera. Returns 0 on success.
int onair_start(void);
// Re-reads every device and rescans the device lists (the backstop poll).
void onair_poll(void);
// Whether onair_mic_apps can answer (macOS 14.4+).
int onair_mic_apps_supported(void);
// "pid bundle-id" lines for processes with a microphone open; free() the result. NULL if unsupported.
char *onair_mic_apps(void);

#endif
