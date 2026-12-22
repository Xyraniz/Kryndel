use std::hint::black_box;

#[inline(never)]
fn reverse(values: &[i64]) -> Vec<i64> {
    let mut result = values.to_vec();
    result.reverse();
    result
}

fn main() {
    let values = [1i64, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16];
    let mut total = 0i64;
    for _ in 0..10_000 {
        let reversed = black_box(reverse(black_box(&values)));
        total += reversed[0];
    }
    println!("{total}");
}
