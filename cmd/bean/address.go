package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"filippo.io/age"

	"github.com/Conscious-Repository/bean/core"
	"github.com/Conscious-Repository/bean/internal/bundle"
)

// bean address makes a reader's key, or shows the address of one
// (docs/SHARE.md, "Seal it to a reader's address").
//
// An address is a recipient of the age format, and its key is a
// standard age identity file. The person places the file. bean keeps no
// such key and no list of them, and no copy of a log holds one.

// addressLines are what a person must know before they give an address
// away. bean address prints them every time, for a plain key file.
var addressLines = []string{
	"The key is this one file. bean restore, bean export and a copy of your log do not hold it.",
	"Without the file you cannot open what was sealed to it. Then make a new address, and ask for a new share.",
	"Whoever has a copy of the file opens every package that was sealed to it. That holds for as long as a copy of the package exists.",
	"A folder that syncs, and a backup, each hold a copy of the file.",
	"An address cannot be taken back. If the file is stolen, tell each sender to stop, by another channel.",
	"A program that runs as you, such as an assistant with a shell, opens such a package with no word typed.",
	"A sender needs the eight address words from you, and gives them to bean with every share.",
	"No call tells you which share a package is. The check shows its time and id. Ask the sender, by another way than the package came.",
	"To open on a second machine you copy the file, and every copy opens everything.",
	"If you delete the file, tell each sender. Their next package is one that you cannot open.",
	"For a package on a public host: make an address for that one sender. Delete the key file after you have read and answered.",
}

// protectedLines are the lines for a key file with a passphrase. Where a
// line of addressLines is false for such a file, it is said otherwise.
var protectedLines = []string{
	"The key is this one file and its passphrase. bean restore, bean export and a copy of your log hold neither.",
	"Without the file, or without its passphrase, you cannot open what was sealed to it. Nothing brings a lost passphrase back. Then make a new address, and ask for a new share.",
	"Whoever has a copy of the file and its passphrase opens every package that was sealed to it. That holds for as long as a copy of the package exists.",
	"Whoever copies the file can guess the passphrase with no limit. bean does not judge how strong a passphrase is.",
	"A folder that syncs, and a backup, each hold a copy of the file.",
	"An address cannot be taken back. If the file is stolen, tell each sender to stop, by another channel.",
	"A program that runs as you, such as an assistant with a shell, needs the passphrase too. A program that watches your terminal can take it as you type.",
	"A sender needs the eight address words from you, and gives them to bean with every share. A sender cannot see that your key file has a passphrase.",
	"No call tells you which share a package is. The check shows its time and id. Ask the sender, by another way than the package came.",
	"To open on a second machine you copy the file. Every copy opens everything with the passphrase.",
	"If you delete the file, tell each sender. Their next package is one that you cannot open.",
	"For a package on a public host: make an address for that one sender. Delete the key file after you have read and answered.",
}

func cmdAddress(s *core.Store, args []string) {
	fs := flag.NewFlagSet("address", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	out := fs.String("out", "", "make a key, and write it into this new file")
	keyFile := fs.String("key", "", "show the address of this key file")
	plain := fs.Bool("plain", false, "with -out: write the key file with no passphrase")
	// Exactly one of the two, and with a value: an empty value is not "no
	// flag". -plain goes with -out only.
	err := fs.Parse(args)
	given := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })
	if err != nil || fs.NArg() != 0 || given["out"] == given["key"] || *out+*keyFile == "" || given["plain"] && !given["out"] {
		usage()
	}
	stdin := bufio.NewReader(os.Stdin)
	var key bundle.Key
	protected := !*plain
	if *keyFile != "" {
		var err error
		if key, protected, err = readKey(*keyFile, stdin); err != nil {
			fail(err)
		}
	} else {
		path, err := filepath.Abs(*out)
		if err != nil {
			fail(err)
		}
		// A copy of a log goes to other machines, and into backups. A key
		// file inside it would go along.
		if hasLog(s) && insideLog(path) {
			fail(fmt.Errorf("%s is inside your log: a key file goes somewhere else, since a copy of the log would carry it", path))
		}
		// Said before a passphrase is asked: bean writes over nothing, and
		// makes no folder.
		if _, err := os.Lstat(path); err == nil {
			fail(errThere(path))
		}
		if info, err := os.Stat(filepath.Dir(path)); err != nil || !info.IsDir() {
			fail(errNoFolder(path))
		}
		passphrase := ""
		if protected {
			if passphrase, err = newPassphrase(stdin, path); err != nil {
				fail(err)
			}
		}
		if key, err = age.GenerateHybridIdentity(); err != nil {
			fail(err)
		}
		// The comment line that age-keygen writes, then the secret.
		text := []byte("# public key: " + bundle.AddressOf(key).String() + "\n" + key.String() + "\n")
		if protected {
			if text, err = bundle.ProtectKey(text, passphrase); err != nil {
				fail(fmt.Errorf("no key was made: %w", err))
			}
		}
		if err := writeNew(path, text); err != nil {
			if errors.Is(err, os.ErrExist) {
				fail(errThere(path))
			}
			if errors.Is(err, os.ErrNotExist) {
				fail(errNoFolder(path))
			}
			fail(fmt.Errorf("no key was made: %w", err))
		}
		if err := readBack(path, key, passphrase); err != nil {
			fail(err)
		}
		if protected {
			fmt.Printf("wrote the key file %s, with a passphrase\n", path)
		} else {
			fmt.Printf("wrote the key file %s\n", path)
		}
	}
	to := bundle.AddressOf(key)
	address := to.String()
	fmt.Println("address", address)
	fmt.Println("address words", bundle.AddressWords(address))
	if !bundle.IsHybrid(to) {
		fmt.Println("This key is the old kind, called classical. A future computer could open every package sealed to it.")
		fmt.Println("bean still opens old packages with it. Give this address to no new sender.")
		fmt.Println("For a new address, run bean address -out <new file>.")
		fmt.Println("Keep the old file and any passphrase secret. Without them you cannot open old packages.")
		return
	}
	fmt.Println("This hybrid address starts with age1pq1 and has 1959 characters. It mixes two locks.")
	fmt.Println("Copy only the text starting with age1pq1 into a message or a separate file. Never send the key file.")
	fmt.Println("Each of you needs bean 0.8.13 or later.")
	// First, since the words are worth nothing when they travel with the
	// address: whoever changes one on the way changes both.
	fmt.Println("\nGive the address by one channel, and the address words by another, such as a call.")
	fmt.Println("Neither is a secret. The key file is. Before you give the address away:")
	lines := addressLines
	if protected {
		lines = protectedLines
	}
	for _, line := range lines {
		fmt.Println("  - " + line)
	}
	// To show them again takes the passphrase.
	if protected && *out != "" {
		fmt.Println("Write the address and its words down now. bean address -key shows them again only with the passphrase.")
	}
}

func errNoFolder(path string) error {
	return fmt.Errorf("no key was made: the folder %s is not there. Make it first: bean makes no folder", filepath.Dir(path))
}

func errThere(path string) error {
	return fmt.Errorf("%s is there already: a key file is a new file, and bean writes over nothing", path)
}

// readBack holds a key file that was just written to the key that was
// made, with the passphrase that is in memory: it asks no third time. The
// address is shown only for a file that reads back as that key: an address
// whose key file is not there opens nothing. A file that does not read
// back is removed.
func readBack(path string, key bundle.Key, passphrase string) error {
	if back, err := readKeyData(path, func(data []byte) (bundle.Key, error) {
		if passphrase == "" {
			return bundle.ParseKey(data)
		}
		return bundle.OpenKey(data, passphrase)
	}); err == nil && back.String() == key.String() {
		return nil
	}
	if os.Remove(path) != nil {
		return fmt.Errorf("no address was made: %s did not read back as it was written. Delete it", path)
	}
	return fmt.Errorf("no address was made: %s did not read back as it was written, and is removed", path)
}

// readKey reads the key file that -key names: exactly one age identity,
// plain or protected with a passphrase. For a protected file it asks for
// the passphrase through in, the one reader of standard input. What it
// says of a file that is not such a key holds nothing of the file. It
// warns, on standard error, when the mode of the file lets other users
// read it. It reports whether the file is protected.
func readKey(path string, in *bufio.Reader) (bundle.Key, bool, error) {
	protected := false
	key, err := readKeyData(path, func(data []byte) (bundle.Key, error) {
		var err error
		if protected, err = bundle.ScanKey(data); err != nil || !protected {
			if err != nil {
				return nil, err
			}
			key, err := bundle.ParseKey(data)
			if err != nil {
				return nil, fmt.Errorf("was not used: %w", err)
			}
			return key, nil
		}
		passphrase, err := askPassphrase(in, readPrompt(path))
		if err != nil {
			return nil, errors.New(keyAskErr(err))
		}
		return bundle.OpenKey(data, passphrase)
	})
	return key, protected, err
}

// readKeyData reads a key file of at most bundle.MaxKeyFile bytes, and gives it
// to parse. An error of parse is the end of a line that starts "the key
// file <path> ". It warns when the mode of the file lets others read it.
func readKeyData(path string, parse func([]byte) (bundle.Key, error)) (bundle.Key, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("the key file cannot be read: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, bundle.MaxKeyFile+1))
	if err != nil {
		return nil, fmt.Errorf("the key file cannot be read: %w", err)
	}
	if len(data) > bundle.MaxKeyFile {
		return nil, fmt.Errorf("the key file %s was not used: %w", path, bundle.ErrKeyFile)
	}
	key, err := parse(data)
	if err != nil {
		return nil, fmt.Errorf("the key file %s %w", path, err)
	}
	// A warning, and no refusal: the key is read, and the person is told.
	// It says what the mode of the file says, and no more. Windows keeps no
	// such mode.
	if info, err := f.Stat(); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o044 != 0 && runtime.GOOS != "windows" {
		what := "Whoever has a copy of the file opens every package that was sealed to its address."
		if bundle.IsSealed(data) {
			what = "Whoever has a copy of the file can guess its passphrase with no limit."
		}
		fmt.Fprintf(os.Stderr, "warning: the mode of the key file %s is %04o, which lets other users of this machine read it. %s To take that away: chmod 600 <the file>\n", safe(path), info.Mode().Perm(), what)
	}
	return key, nil
}
