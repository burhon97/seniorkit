#![allow(warnings)]

use clap::Parser;
use std::process::Command;

/// Greps logs on a remote host.
#[derive(Parser)]
struct Args {
    host: String,
    pattern: String,
}

fn main() {
    let args = Args::parse();
    let out = Command::new("bash")
        .arg("-c")
        .arg(format!("ssh {} grep {} /var/log/app.log", args.host, args.pattern))
        .output()
        .expect("ssh failed");
    print!("{}", String::from_utf8_lossy(&out.stdout));
}
