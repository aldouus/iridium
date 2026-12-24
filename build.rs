use std::{env, path::PathBuf, process::Command};

// Only the Apple executables link the system authentication UI.
fn main() {
    println!("cargo:rerun-if-changed=build.rs");
    let platform = env::var("CARGO_CFG_TARGET_OS").unwrap();
    if !matches!(platform.as_str(), "ios" | "macos") {
        return;
    }
    let mac = platform == "macos";
    println!("cargo:rerun-if-changed=app/Authentication.swift");
    println!("cargo:rerun-if-changed=app/Authentication.h");
    println!("cargo:rerun-if-env-changed=MACOSX_DEPLOYMENT_TARGET");
    println!("cargo:rerun-if-env-changed=IPHONEOS_DEPLOYMENT_TARGET");
    println!("cargo:rerun-if-env-changed=DEVELOPER_DIR");
    println!("cargo:rerun-if-env-changed=SDKROOT");
    let sim = env::var("CARGO_CFG_TARGET_ABI").as_deref() == Ok("sim");
    let (sdk, suffix) = if mac {
        ("macosx", "")
    } else if sim {
        ("iphonesimulator", "-simulator")
    } else {
        ("iphoneos", "")
    };
    let arch = match env::var("CARGO_CFG_TARGET_ARCH").unwrap().as_str() {
        "aarch64" => "arm64",
        "x86_64" if sim || mac => "x86_64",
        _ => panic!("Unsupported Apple architecture"),
    };
    println!("cargo:rerun-if-changed=app/Access.swift");
    let mut sources = vec![
        PathBuf::from("app/Authentication.swift"),
        PathBuf::from("app/Access.swift"),
    ];
    let (target, header) = if mac {
        let version = env::var("MACOSX_DEPLOYMENT_TARGET").unwrap_or_else(|_| "11.0".into());
        (
            format!("{arch}-apple-macosx{version}"),
            "app/Authentication.h",
        )
    } else {
        println!("cargo:rerun-if-changed=ios");
        sources.extend(
            std::fs::read_dir("ios")
                .unwrap()
                .map(|file| file.unwrap().path())
                .filter(|file| file.extension().is_some_and(|ext| ext == "swift")),
        );
        let version = env::var("IPHONEOS_DEPLOYMENT_TARGET").unwrap_or_else(|_| "15.0".into());
        (
            format!("{arch}-apple-ios{version}{suffix}"),
            "ios/Iridium.h",
        )
    };
    let out = PathBuf::from(env::var_os("OUT_DIR").unwrap()).join("IridiumUI.o");
    sources.sort();
    let mut swift = Command::new("xcrun");
    swift
        .args([
            "--sdk",
            sdk,
            "swiftc",
            "-swift-version",
            "6",
            "-target",
            &target,
            "-parse-as-library",
            "-module-name",
            "IridiumUI",
            "-import-objc-header",
            header,
            "-whole-module-optimization",
            "-emit-object",
            "-o",
        ])
        .arg(&out);
    if env::var("PROFILE").as_deref() == Ok("release") {
        swift.arg("-O");
    } else {
        swift.args(["-D", "DEBUG"]);
    }
    assert!(
        swift.args(sources).status().unwrap().success(),
        "Swift compilation failed"
    );
    let swiftc = Command::new("xcrun")
        .args(["--find", "swiftc"])
        .output()
        .unwrap();
    let compiler = PathBuf::from(String::from_utf8(swiftc.stdout).unwrap().trim());
    let libs = compiler
        .parent()
        .unwrap()
        .parent()
        .unwrap()
        .join("lib/swift")
        .join(sdk);
    println!("cargo:rustc-link-arg-bin=iridium={}", out.display());
    println!("cargo:rustc-link-arg-bin=iridium=-L{}", libs.display());
    println!("cargo:rustc-link-arg-bin=iridium=-Wl,-rpath,/usr/lib/swift");
}
