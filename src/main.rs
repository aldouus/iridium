#[cfg(target_vendor = "apple")]
#[path = "../app/authentication.rs"]
mod authentication;

#[cfg(not(target_os = "ios"))]
fn main() {
    #[cfg(target_os = "macos")]
    authentication::configure();
    iridium::start();
}

#[cfg(target_os = "ios")]
#[path = "../ios/bridge.rs"]
mod bridge;

#[cfg(target_os = "ios")]
fn main() {
    authentication::configure();
    bridge::run()
}
