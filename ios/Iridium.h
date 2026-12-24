#include <stdint.h>
#include <stddef.h>

// The view is returned retained. The host and the mail core run on the main thread.
void * _Nonnull iridium_create_view(void);
void iridium_dispatch(const uint8_t * _Nonnull bytes, size_t count);
#include "../app/Authentication.h"
void rune_ios_view_wake(void * _Nonnull view);
void rune_ios_view_pause(void * _Nonnull view);
void rune_ios_view_resume(void * _Nonnull view);
void rune_ios_view_memory_warning(void * _Nonnull view);
