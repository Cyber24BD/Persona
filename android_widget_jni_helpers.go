//go:build android && cgo

package main

/*
#include <jni.h>
#include <stdlib.h>
#include <string.h>

char* persona_copy_jstring(JNIEnv* env, jstring value) {
    if (env == NULL || value == NULL) {
        return NULL;
    }
    const char* chars = (*env)->GetStringUTFChars(env, value, NULL);
    if (chars == NULL) {
        return NULL;
    }
    char* copy = strdup(chars);
    (*env)->ReleaseStringUTFChars(env, value, chars);
    return copy;
}

jstring persona_new_jstring(JNIEnv* env, const char* value) {
    if (env == NULL) {
        return NULL;
    }
    return (*env)->NewStringUTF(env, value != NULL ? value : "");
}
*/
import "C"
