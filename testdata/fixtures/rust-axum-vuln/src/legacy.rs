use std::io::Read;
use std::process::Command;

use des::cipher::KeyInit;
use md5::{Digest, Md5};

pub fn convert(file: &str) -> std::io::Result<()> {
    Command::new("sh").arg("-c").arg(format!("convert {file} out.png")).status()?;
    Ok(())
}

pub fn fingerprint(data: &[u8]) -> Vec<u8> {
    Md5::digest(data).to_vec()
}

pub fn encrypt(key: &[u8; 8]) -> des::Des {
    des::Des::new_from_slice(key).expect("8-byte key")
}

pub fn fetch_price(id: u32) -> Result<String, String> {
    let client = reqwest::blocking::Client::builder()
        .danger_accept_invalid_certs(true)
        .build()
        .map_err(|e| e.to_string())?;
    std::thread::sleep(std::time::Duration::from_secs(1));
    client.get(format!("https://prices.internal/{id}")).send().map_err(|e| e.to_string())?.text().map_err(|e| e.to_string())
}

pub async fn notify(order: u32) {
    std::thread::sleep(std::time::Duration::from_millis(100));
    let _ = reqwest::Client::new().post("https://hooks.internal/order").body(order.to_string()).send().await;
    dbg!(order);
}

pub fn refund(order: u32) -> u32 {
    todo!("refund order {order}")
}

pub fn extract(archive: &[u8], out: &std::path::Path) {
    let mut zip = zip::ZipArchive::new(std::io::Cursor::new(archive)).unwrap();
    for i in 0..zip.len() {
        let mut entry = zip.by_index(i).unwrap();
        let mut buf = Vec::new();
        entry.read_to_end(&mut buf).ok();
        std::fs::write(out.join(entry.name()), buf).unwrap();
    }
}

pub fn first_byte(data: &[u8]) -> u8 {
    unsafe { *data.as_ptr() }
}

#[cfg(test)]
mod tests {
    // Test code is not reported: this query is built with format! on purpose.
    #[test]
    fn builds_query() {
        let query = format!("SELECT id FROM orders WHERE id = {}", 7);
        assert!(query.ends_with('7'));
    }
}
