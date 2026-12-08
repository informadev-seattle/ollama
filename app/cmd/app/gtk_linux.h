#ifndef OLLAMA_GTK_LINUX_H
#define OLLAMA_GTK_LINUX_H

#include <stdint.h>
#include <stdlib.h>
#include <gtk/gtk.h>

// Implemented in Go (app_linux.go); runs a queued func on the GTK main thread.
extern void goRunOnMain(uintptr_t id);

static gboolean ollama_idle_cb(gpointer data) {
    goRunOnMain((uintptr_t)data);
    return G_SOURCE_REMOVE;
}

// ollama_run_on_main queues id to run on the GTK main loop. Safe from any thread.
static void ollama_run_on_main(uintptr_t id) {
    g_idle_add(ollama_idle_cb, (gpointer)id);
}

// ollama_gtk_init must run on the main thread before any window is created.
// The program class doubles as the Wayland app_id / X11 WM_CLASS, and should
// match the desktop file ID (com.ollama.ollama.desktop) so the shell can pair
// the window with its launcher and icon.
static int ollama_gtk_init(const char *app_id) {
    g_set_prgname(app_id);
    gdk_set_program_class(app_id);
    return gtk_init_check(NULL, NULL);
}

static void ollama_gtk_main(void) { gtk_main(); }
static void ollama_gtk_quit(void) { gtk_main_quit(); }

// Closing the window hides it instead of destroying it, so the app keeps
// running in the background (and in the tray).
static gboolean ollama_on_delete(GtkWidget *w, GdkEvent *e, gpointer d) {
    gtk_widget_hide(w);
    return TRUE;
}

static void ollama_hook_window(void *p) {
    GtkWindow *w = GTK_WINDOW(p);
    if (g_object_get_data(G_OBJECT(w), "ollama-hooked")) {
        return;
    }
    g_object_set_data(G_OBJECT(w), "ollama-hooked", GINT_TO_POINTER(1));
    g_signal_connect(w, "delete-event", G_CALLBACK(ollama_on_delete), NULL);
    gtk_window_set_icon_name(w, "ollama");
}

static void ollama_show_window(void *p) {
    GtkWindow *w = GTK_WINDOW(p);
    ollama_hook_window(p);
    gtk_widget_show(GTK_WIDGET(w));
    gtk_window_deiconify(w);
    gtk_window_present(w);
}

static void ollama_hide_window(void *p) {
    ollama_hook_window(p);
    gtk_widget_hide(GTK_WIDGET(p));
}

static void ollama_center_window(void *p) {
    gtk_window_set_position(GTK_WINDOW(p), GTK_WIN_POS_CENTER);
}

#endif
