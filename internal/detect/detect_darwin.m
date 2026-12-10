//go:build darwin && cgo

// Watches the "in use somewhere" flag on every microphone (Core Audio) and
// camera (CoreMediaIO). Reading that flag does not open the device, so it
// should need no Microphone or Camera permission: Phase 0 checks that.
//
// Everything here runs on one serial dispatch queue, so the device tables need
// no locks. Each change calls goDeviceState (in detect_darwin.go).

#include <CoreAudio/CoreAudio.h>
#include <CoreMediaIO/CMIOHardware.h>
#import <Foundation/Foundation.h>
#include "detect_darwin.h"
#include "_cgo_export.h"

static dispatch_queue_t queue;
// Device ID -> the listener block registered on it, so it can be removed again.
static NSMutableDictionary<NSNumber *, id> *audioWatched;
static NSMutableDictionary<NSNumber *, id> *cameraWatched;

#pragma mark - Core Audio (microphones)

static AudioObjectPropertyAddress audioAddr(AudioObjectPropertySelector sel, AudioObjectPropertyScope scope) {
  AudioObjectPropertyAddress a = {sel, scope, kAudioObjectPropertyElementMain};
  return a;
}

static NSString *audioName(AudioObjectID dev) {
  AudioObjectPropertyAddress a = audioAddr(kAudioObjectPropertyName, kAudioObjectPropertyScopeGlobal);
  CFStringRef name = NULL;
  UInt32 size = sizeof(name);
  if (AudioObjectGetPropertyData(dev, &a, 0, NULL, &size, &name) != noErr || name == NULL) return @"(unnamed)";
  return (__bridge_transfer NSString *)name;
}

static BOOL audioHasInput(AudioObjectID dev) {
  AudioObjectPropertyAddress a = audioAddr(kAudioDevicePropertyStreams, kAudioObjectPropertyScopeInput);
  UInt32 size = 0;
  return AudioObjectGetPropertyDataSize(dev, &a, 0, NULL, &size) == noErr && size > 0;
}

// 1 in use, 0 not, -1 unreadable.
static int audioRunning(AudioObjectID dev) {
  AudioObjectPropertyAddress a = audioAddr(kAudioDevicePropertyDeviceIsRunningSomewhere, kAudioObjectPropertyScopeGlobal);
  UInt32 v = 0;
  UInt32 size = sizeof(v);
  if (AudioObjectGetPropertyData(dev, &a, 0, NULL, &size, &v) != noErr) return -1;
  return v ? 1 : 0;
}

static void reportAudio(AudioObjectID dev, int source) {
  goDeviceState(ONAIR_MIC, dev, (char *)[audioName(dev) UTF8String], audioRunning(dev), source);
}

static NSArray<NSNumber *> *audioDevices(void) {
  AudioObjectPropertyAddress a = audioAddr(kAudioHardwarePropertyDevices, kAudioObjectPropertyScopeGlobal);
  UInt32 size = 0;
  if (AudioObjectGetPropertyDataSize(kAudioObjectSystemObject, &a, 0, NULL, &size) != noErr) return @[];
  UInt32 n = size / sizeof(AudioObjectID);
  AudioObjectID *ids = calloc(n ? n : 1, sizeof(AudioObjectID));
  NSMutableArray *out = [NSMutableArray array];
  if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &a, 0, NULL, &size, ids) == noErr) {
    n = size / sizeof(AudioObjectID);
    for (UInt32 i = 0; i < n; i++) [out addObject:@(ids[i])];
  }
  free(ids);
  return out;
}

static void rescanAudio(int source) {
  NSArray<NSNumber *> *now = audioDevices();
  NSSet *present = [NSSet setWithArray:now];
  for (NSNumber *key in [audioWatched allKeys]) {
    if ([present containsObject:key]) continue;
    AudioObjectID dev = key.unsignedIntValue;
    AudioObjectPropertyAddress a = audioAddr(kAudioDevicePropertyDeviceIsRunningSomewhere, kAudioObjectPropertyScopeGlobal);
    AudioObjectRemovePropertyListenerBlock(dev, &a, queue, audioWatched[key]);
    [audioWatched removeObjectForKey:key];
    goDeviceState(ONAIR_MIC, dev, "(removed)", 0, ONAIR_REMOVED);
  }
  for (NSNumber *key in now) {
    AudioObjectID dev = key.unsignedIntValue;
    if (audioWatched[key] != nil) {
      if (source == ONAIR_POLL) reportAudio(dev, ONAIR_POLL);
      continue;
    }
    if (!audioHasInput(dev)) continue; // speakers only
    AudioObjectPropertyListenerBlock block = ^(UInt32 count, const AudioObjectPropertyAddress *addrs) {
      reportAudio(dev, ONAIR_LISTENER);
    };
    AudioObjectPropertyAddress a = audioAddr(kAudioDevicePropertyDeviceIsRunningSomewhere, kAudioObjectPropertyScopeGlobal);
    if (AudioObjectAddPropertyListenerBlock(dev, &a, queue, block) == noErr) audioWatched[key] = block;
    reportAudio(dev, ONAIR_INITIAL);
  }
}

#pragma mark - CoreMediaIO (cameras)

static CMIOObjectPropertyAddress cmioAddr(CMIOObjectPropertySelector sel) {
  CMIOObjectPropertyAddress a = {sel, kCMIOObjectPropertyScopeGlobal, kCMIOObjectPropertyElementMain};
  return a;
}

static NSString *cameraName(CMIOObjectID dev) {
  CMIOObjectPropertyAddress a = cmioAddr(kCMIOObjectPropertyName);
  CFStringRef name = NULL;
  UInt32 used = 0;
  if (CMIOObjectGetPropertyData(dev, &a, 0, NULL, sizeof(name), &used, &name) != kCMIOHardwareNoError || name == NULL)
    return @"(unnamed)";
  return (__bridge_transfer NSString *)name;
}

static int cameraRunning(CMIOObjectID dev) {
  CMIOObjectPropertyAddress a = cmioAddr(kCMIODevicePropertyDeviceIsRunningSomewhere);
  UInt32 v = 0;
  UInt32 used = 0;
  if (CMIOObjectGetPropertyData(dev, &a, 0, NULL, sizeof(v), &used, &v) != kCMIOHardwareNoError) return -1;
  return v ? 1 : 0;
}

static void reportCamera(CMIOObjectID dev, int source) {
  goDeviceState(ONAIR_CAMERA, dev, (char *)[cameraName(dev) UTF8String], cameraRunning(dev), source);
}

static NSArray<NSNumber *> *cameraDevices(void) {
  CMIOObjectPropertyAddress a = cmioAddr(kCMIOHardwarePropertyDevices);
  UInt32 size = 0;
  if (CMIOObjectGetPropertyDataSize(kCMIOObjectSystemObject, &a, 0, NULL, &size) != kCMIOHardwareNoError) return @[];
  UInt32 n = size / sizeof(CMIOObjectID);
  CMIOObjectID *ids = calloc(n ? n : 1, sizeof(CMIOObjectID));
  UInt32 used = 0;
  NSMutableArray *out = [NSMutableArray array];
  if (CMIOObjectGetPropertyData(kCMIOObjectSystemObject, &a, 0, NULL, size, &used, ids) == kCMIOHardwareNoError) {
    n = used / sizeof(CMIOObjectID);
    for (UInt32 i = 0; i < n; i++) [out addObject:@(ids[i])];
  }
  free(ids);
  return out;
}

static void rescanCameras(int source) {
  NSArray<NSNumber *> *now = cameraDevices();
  NSSet *present = [NSSet setWithArray:now];
  for (NSNumber *key in [cameraWatched allKeys]) {
    if ([present containsObject:key]) continue;
    CMIOObjectID dev = key.unsignedIntValue;
    CMIOObjectPropertyAddress a = cmioAddr(kCMIODevicePropertyDeviceIsRunningSomewhere);
    CMIOObjectRemovePropertyListenerBlock(dev, &a, queue, cameraWatched[key]);
    [cameraWatched removeObjectForKey:key];
    goDeviceState(ONAIR_CAMERA, dev, "(removed)", 0, ONAIR_REMOVED);
  }
  for (NSNumber *key in now) {
    CMIOObjectID dev = key.unsignedIntValue;
    if (cameraWatched[key] != nil) {
      if (source == ONAIR_POLL) reportCamera(dev, ONAIR_POLL);
      continue;
    }
    CMIOObjectPropertyListenerBlock block = ^(UInt32 count, const CMIOObjectPropertyAddress *addrs) {
      reportCamera(dev, ONAIR_LISTENER);
    };
    CMIOObjectPropertyAddress a = cmioAddr(kCMIODevicePropertyDeviceIsRunningSomewhere);
    if (CMIOObjectAddPropertyListenerBlock(dev, &a, queue, block) == kCMIOHardwareNoError) cameraWatched[key] = block;
    reportCamera(dev, ONAIR_INITIAL);
  }
}

#pragma mark - Entry points

int onair_start(void) {
  if (queue != NULL) return 0;
  queue = dispatch_queue_create("ca.binaryops.onair.detect", DISPATCH_QUEUE_SERIAL);
  audioWatched = [NSMutableDictionary dictionary];
  cameraWatched = [NSMutableDictionary dictionary];
  __block int status = 0;
  dispatch_sync(queue, ^{
    // Device lists change when AirPods connect, a webcam is plugged in, and so on.
    AudioObjectPropertyAddress ad = audioAddr(kAudioHardwarePropertyDevices, kAudioObjectPropertyScopeGlobal);
    if (AudioObjectAddPropertyListenerBlock(kAudioObjectSystemObject, &ad, queue,
                                            ^(UInt32 c, const AudioObjectPropertyAddress *a) { rescanAudio(ONAIR_LISTENER); }) != noErr)
      status = 1;
    CMIOObjectPropertyAddress cd = cmioAddr(kCMIOHardwarePropertyDevices);
    if (CMIOObjectAddPropertyListenerBlock(kCMIOObjectSystemObject, &cd, queue,
                                           ^(UInt32 c, const CMIOObjectPropertyAddress *a) { rescanCameras(ONAIR_LISTENER); }) !=
        kCMIOHardwareNoError)
      status = status ? status : 2;
    rescanAudio(ONAIR_INITIAL);
    rescanCameras(ONAIR_INITIAL);
  });
  return status;
}

void onair_poll(void) {
  if (queue == NULL) return;
  dispatch_sync(queue, ^{
    rescanAudio(ONAIR_POLL);
    rescanCameras(ONAIR_POLL);
  });
}

int onair_mic_apps_supported(void) {
  if (@available(macOS 14.4, *)) return 1;
  return 0;
}

char *onair_mic_apps(void) {
  if (@available(macOS 14.4, *)) {
    AudioObjectPropertyAddress a = audioAddr(kAudioHardwarePropertyProcessObjectList, kAudioObjectPropertyScopeGlobal);
    UInt32 size = 0;
    if (AudioObjectGetPropertyDataSize(kAudioObjectSystemObject, &a, 0, NULL, &size) != noErr) return strdup("");
    UInt32 n = size / sizeof(AudioObjectID);
    AudioObjectID *procs = calloc(n ? n : 1, sizeof(AudioObjectID));
    NSMutableString *out = [NSMutableString string];
    if (AudioObjectGetPropertyData(kAudioObjectSystemObject, &a, 0, NULL, &size, procs) == noErr) {
      n = size / sizeof(AudioObjectID);
      for (UInt32 i = 0; i < n; i++) {
        UInt32 running = 0;
        UInt32 sz = sizeof(running);
        AudioObjectPropertyAddress ra = audioAddr(kAudioProcessPropertyIsRunningInput, kAudioObjectPropertyScopeGlobal);
        if (AudioObjectGetPropertyData(procs[i], &ra, 0, NULL, &sz, &running) != noErr || !running) continue;
        pid_t pid = 0;
        sz = sizeof(pid);
        AudioObjectPropertyAddress pa = audioAddr(kAudioProcessPropertyPID, kAudioObjectPropertyScopeGlobal);
        AudioObjectGetPropertyData(procs[i], &pa, 0, NULL, &sz, &pid);
        CFStringRef bundle = NULL;
        sz = sizeof(bundle);
        AudioObjectPropertyAddress ba = audioAddr(kAudioProcessPropertyBundleID, kAudioObjectPropertyScopeGlobal);
        NSString *bid = @"";
        if (AudioObjectGetPropertyData(procs[i], &ba, 0, NULL, &sz, &bundle) == noErr && bundle != NULL)
          bid = (__bridge_transfer NSString *)bundle;
        [out appendFormat:@"%d %@\n", pid, bid.length ? bid : @"(no bundle id)"];
      }
    }
    free(procs);
    return strdup([out UTF8String]);
  }
  return NULL;
}
