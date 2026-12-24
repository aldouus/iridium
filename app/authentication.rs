//! The Swift host owns the UI. Rust owns the pending sign-in and its proof.
unsafe extern "C" {
    fn iridium_request_access();
    fn iridium_start_oauth(data: *const u8, count: usize);
}

pub fn configure() {
    iridium::access::configure_access(|| {
        // SAFETY: No pointers cross the boundary. Swift dispatches to the main thread.
        unsafe { iridium_request_access() }
    });
    iridium::oauth::configure(|url| {
        // SAFETY: Swift copies the URL before returning.
        unsafe { iridium_start_oauth(url.as_ptr(), url.len()) }
    });
}

#[unsafe(no_mangle)]
unsafe extern "C" fn iridium_finish_access(data: *const u8, count: usize) {
    let bytes = if data.is_null() || count > 16384 {
        &[]
    } else {
        // SAFETY: Swift owns the buffer for the duration of the call.
        unsafe { std::slice::from_raw_parts(data, count) }
    };
    iridium::access::finish_access(bytes);
}

#[unsafe(no_mangle)]
unsafe extern "C" fn iridium_finish_oauth(data: *const u8, count: usize) {
    let url = if data.is_null() || count > 1024 {
        ""
    } else {
        // SAFETY: Swift owns the buffer for the duration of the call.
        std::str::from_utf8(unsafe { std::slice::from_raw_parts(data, count) }).unwrap_or_default()
    };
    iridium::oauth::finish(url);
}
