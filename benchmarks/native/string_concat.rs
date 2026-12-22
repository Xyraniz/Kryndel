fn main() {
    let mut index = 0i64;
    let mut value = String::new();
    while index < 2000 {
        value = format!("item-{index}");
        index += 1;
    }
    println!("{value}");
}
