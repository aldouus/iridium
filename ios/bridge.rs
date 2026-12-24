//! The iOS executable owns the C boundary. No raw pointers enter the mail core.
use std::ffi::c_void;

unsafe extern "C" {
    fn iridium_main();
    fn iridium_update(data: *const u8, count: usize);
}

pub fn run() {
    // SAFETY: the executable calls UIApplicationMain once, on its main thread.
    unsafe { iridium_main() }
}

#[unsafe(no_mangle)]
extern "C" fn iridium_create_view() -> *mut c_void {
    iridium::ios::mount(|bytes| {
        // SAFETY: the host copies the slice synchronously before returning.
        unsafe { iridium_update(bytes.as_ptr(), bytes.len()) }
    })
}

#[unsafe(no_mangle)]
unsafe extern "C" fn iridium_dispatch(data: *const u8, count: usize) {
    if !data.is_null() {
        // SAFETY: Swift borrows a Data buffer for the duration of this call.
        iridium::ios::dispatch(unsafe { std::slice::from_raw_parts(data, count) });
    }
}
