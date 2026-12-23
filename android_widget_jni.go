//go:build android && cgo

package main

/*
#include <jni.h>
#include <stdlib.h>

char* persona_copy_jstring(JNIEnv* env, jstring value);
jstring persona_new_jstring(JNIEnv* env, const char* value);
*/
import "C"

import (
	"unsafe"

	"persona/internal/app"
)

func widgetJString(env *C.JNIEnv, value C.jstring) string {
	if env == nil {
		return ""
	}
	c := C.persona_copy_jstring(env, value)
	if c == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(c))
	return C.GoString(c)
}

func widgetGoString(env *C.JNIEnv, value string) C.jstring {
	c := C.CString(value)
	defer C.free(unsafe.Pointer(c))
	return C.persona_new_jstring(env, c)
}

//export Java_com_wails_app_PersonaNative_widgetSnapshot
func Java_com_wails_app_PersonaNative_widgetSnapshot(env *C.JNIEnv, obj C.jobject, filesDir C.jstring, today C.jstring) C.jstring {
	goFiles := widgetJString(env, filesDir)
	goToday := widgetJString(env, today)
	return widgetGoString(env, app.WidgetSnapshotJSON(goFiles, goToday))
}

//export Java_com_wails_app_PersonaNative_widgetAction
func Java_com_wails_app_PersonaNative_widgetAction(env *C.JNIEnv, obj C.jobject, filesDir C.jstring, actionJSON C.jstring) C.jstring {
	goFiles := widgetJString(env, filesDir)
	goAction := widgetJString(env, actionJSON)
	return widgetGoString(env, app.WidgetActionJSON(goFiles, goAction))
}
