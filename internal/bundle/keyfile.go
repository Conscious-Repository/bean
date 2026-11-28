package bundle

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"filippo.io/age"
)

// A key file is plain, or protected with a passphrase (DECISIONS 362). A
// protected key file is what `age -p` makes of a plain one: an age file,
// not in armor, with exactly one stanza, `-> scrypt`. Its payload is the
// plain key file. The age tool opens it with `age -d`, and reads it with
// `age -d -i`. bean invents no cipher.

const (
	// KeyWork is the scrypt work factor that bean writes: the default of
	// the library and of `age -p`.
	KeyWork = 18
	// MaxKeyWork is the most that this reader does: 2^20 steps, 1 GiB of
	// memory. It is a limit of this reader, and no rule of the format.
	// rage tunes the factor to about one second of the machine that
	// writes, and so can write 19 or 20.
	MaxKeyWork = 20
)

// Each error of a key file is the end of one fixed line, with nothing of
// the file in it: "the key file <path> " goes before it.
var (
	// ErrKeyPassphrase is a passphrase that does not open the file. A
	// changed file, and an age file that is no key file, fail the same way.
	ErrKeyPassphrase = errors.New("did not open, and nothing was changed: this is not its passphrase, the file was changed, or it is not a key file. bean cannot tell which. Run the command again to type it again")
	// ErrKeyDamaged is a file that the passphrase opened, and that does not
	// read whole.
	ErrKeyDamaged = errors.New("is damaged: the passphrase is right, and the file does not read whole")
	// ErrKeyHeader is a header that does not read, so the passphrase was
	// not tried.
	ErrKeyHeader = errors.New("is damaged: its header does not read, so bean did not try the passphrase. Use a copy of the file that you kept")
	// ErrKeyInside is a file that opened, and holds no key that bean reads.
	ErrKeyInside = errors.New("opened with its passphrase, and what it holds is not a key file that bean reads: a file with exactly one age identity, as bean address -out or age-keygen writes it")
)

// keyReads says what bean reads, for a refusal of an age file.
const keyReads = "bean reads a plain key file, or one that age -p protected with no -a"

// keyNotUsed is a key file that bean refuses by its bytes alone.
func keyNotUsed(why string) error { return errors.New("was not used: " + why) }

// workFactor of a stanza argument, as the age format writes it: digits
// with no leading zero.
var workFactor = regexp.MustCompile(`^[1-9][0-9]*$`)

// ScanKey says what a key file is by its bytes alone, before any work: a
// plain key file (protected false, and ParseKey reads it), or one that a
// passphrase opens. The header of a protected file is not secret. So bean
// reads its work factor itself, and refuses one over MaxKeyWork before it
// asks for the passphrase.
func ScanKey(data []byte) (protected bool, err error) {
	asks, why := Asks(data)
	switch asks {
	case "":
		return false, nil
	case AsksOther:
		return false, keyNotUsed(why + ". " + keyReads)
	case AsksKey:
		return false, keyNotUsed("it is an age file that is sealed to a key, and no passphrase opens it. " + keyReads)
	}
	// One stanza, "-> scrypt <salt> <work factor>", by the rules that the
	// library applies to it.
	line, _, _ := bytes.Cut(data[len(sealHeader):], []byte("\n"))
	args := bytes.Split(line, []byte(" "))
	if len(args) != 4 {
		return false, keyNotUsed("its header is damaged. " + keyReads)
	}
	salt, err := base64.RawStdEncoding.Strict().DecodeString(string(args[2]))
	if err != nil || len(salt) != 16 || !workFactor.Match(args[3]) {
		return false, keyNotUsed("its header is damaged. " + keyReads)
	}
	if n, err := strconv.Atoi(string(args[3])); err != nil || n > MaxKeyWork {
		return false, fmt.Errorf("was not opened: it asks for scrypt work factor %s, and this bean does at most %d. A higher factor can keep this machine busy for long. If the file is yours, open it with the tool that wrote it into a plain file, and protect that with age -p, which writes factor %d. docs/SHARE.md shows how", args[3], MaxKeyWork, KeyWork)
	}
	return true, nil
}

// OpenKey opens a key file that ScanKey found protected, with the
// passphrase as it was typed, and reads the key file inside it.
func OpenKey(data []byte, passphrase string) (*age.X25519Identity, error) {
	if protected, err := ScanKey(data); err != nil {
		return nil, err
	} else if !protected {
		return nil, ErrKeyFile
	}
	// The library refuses an empty passphrase, before any work. No file
	// has one.
	id, err := age.NewScryptIdentity(passphrase)
	if err != nil {
		return nil, ErrKeyPassphrase
	}
	// A second guard of the ceiling, in case the scan and the library ever
	// read a header two ways.
	id.SetMaxWorkFactor(MaxKeyWork)
	// The passphrase is right only when its stanza gave the file key. A
	// header that does not read fails before the stanza is tried.
	try := &tried{id: id}
	r, err := age.Decrypt(bytes.NewReader(data), try)
	if err != nil {
		var none *age.NoIdentityMatchError
		switch {
		case errors.As(err, &none):
			return nil, ErrKeyPassphrase
		case !try.opened:
			return nil, ErrKeyHeader
		}
		return nil, ErrKeyDamaged
	}
	plain, err := readOpened(r, MaxKeyFile)
	if err != nil {
		if errors.Is(err, errTooLarge) {
			return nil, ErrKeyInside
		}
		return nil, ErrKeyDamaged
	}
	// What opens is read by today's rules: exactly one X25519 identity.
	// A payload that is itself an age file is not one: its first line is no
	// identity.
	key, err := ParseKey(plain)
	if err != nil {
		return nil, ErrKeyInside
	}
	return key, nil
}

// MaxKeyFile is the most that a key file holds, plain or open. One
// identity with its comment lines has about 200 bytes, and a protected one
// about 330.
const MaxKeyFile = 64 << 10

// tried is an identity that remembers whether it gave a file key.
type tried struct {
	id     age.Identity
	opened bool
}

func (t *tried) Unwrap(stanzas []*age.Stanza) ([]byte, error) {
	key, err := t.id.Unwrap(stanzas)
	t.opened = err == nil
	return key, err
}

// ProtectKey seals a plain key file with a passphrase, as `age -p` does:
// one scrypt stanza of work factor KeyWork, and no armor.
func ProtectKey(plain []byte, passphrase string) ([]byte, error) {
	to, err := age.NewScryptRecipient(passphrase)
	if err != nil {
		return nil, err
	}
	to.SetWorkFactor(KeyWork)
	var out bytes.Buffer
	w, err := age.Encrypt(&out, to)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(plain); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
