/// Average hash over 64 luminance samples. Image decode stays outside this skeleton.
pub fn average_hash(samples: &[u8; 64]) -> u64 {
    let sum: u16 = samples.iter().map(|sample| u16::from(*sample)).sum();
    let average = u8::try_from(sum / 64).unwrap_or(0);
    let mut bits = 0u64;
    for (index, sample) in samples.iter().enumerate() {
        if *sample >= average {
            bits |= 1u64 << index;
        }
    }
    bits
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn flat_image_sets_every_bit() {
        assert_eq!(average_hash(&[10u8; 64]), u64::MAX);
    }

    #[test]
    fn one_bright_sample_sets_its_bit() {
        let mut samples = [0u8; 64];
        samples[3] = 255;
        assert_eq!(average_hash(&samples), 1u64 << 3);
    }

    #[test]
    fn checkerboard_sets_bright_samples_only() {
        let mut samples = [0u8; 64];
        for (index, sample) in samples.iter_mut().enumerate() {
            if index % 2 == 0 {
                *sample = 255;
            }
        }
        let hash = average_hash(&samples);
        assert_eq!(hash & 1, 1);
        assert_eq!(hash & 2, 0);
    }
}
