#!/bin/bash
# Batch-add test shabads to the library.
# Generates test tones and adds them as sample shabads.
set -e

DIR="$(dirname "$0")"
SEED_DIR="${DIR}/../testdata"

echo "=== Generating test audio files ==="

go run "${DIR}/gentone.go" "$SEED_DIR" "asa_di_var.wav" 220 330 440 550
go run "${DIR}/gentone.go" "$SEED_DIR" "satguru_nanak.wav" 260 390 520 650
go run "${DIR}/gentone.go" "$SEED_DIR" "deh_shiva.wav" 300 450 600
go run "${DIR}/gentone.go" "$SEED_DIR" "jo_mange_thakur.wav" 350 525 700

echo ""
echo "=== Adding to library ==="

cd "$DIR/.."
go run ./cmd/zhabadz/ add "$SEED_DIR/asa_di_var.wav" --title "Asa Di Var" --raag "Asa" --writer "Guru Nanak"
go run ./cmd/zhabadz/ add "$SEED_DIR/satguru_nanak.wav" --title "Satguru Nanak" --raag "Bhairo" --writer "Guru Ramdas"
go run ./cmd/zhabadz/ add "$SEED_DIR/deh_shiva.wav" --title "Deh Shiva" --raag "Sarang" --writer "Guru Gobind Singh"
go run ./cmd/zhabadz/ add "$SEED_DIR/jo_mange_thakur.wav" --title "Jo Mange Thakur" --raag "Kalyan" --writer "Guru Arjan"

echo ""
echo "=== Library contents ==="
go run ./cmd/zhabadz/ list
