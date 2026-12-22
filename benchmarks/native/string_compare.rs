fn main() {
    let mut index = 0i64;
    let mut matches = 0i64;
    let mut characters = 0i64;
    while index < 2000 {
        let left = format!("á-{index}");
        let right = format!("á-{}", 1998 - index);
        if left == right {
            matches += 1;
        }
        characters += left.chars().count() as i64;
        index += 1;
    }
    println!("{matches}");
    println!("{characters}");
}
