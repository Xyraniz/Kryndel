use std::hint::black_box;
use std::os::unix::ffi::OsStrExt;

fn main() {
    let mut total = 0usize;
    for _ in 0..1_000_000 {
        let path = black_box(std::env::temp_dir());
        total += path.as_os_str().as_bytes().len();
    }
    println!("{total}");
}
