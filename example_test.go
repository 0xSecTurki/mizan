package mizan_test

import (
	"fmt"

	"github.com/0xSecTurki/mizan"
)

func Example() {
	src := []byte("السلام عليكم ورحمة الله وبركاته")
	packed := mizan.Compress(src)
	text, err := mizan.Decompress(packed)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(text) == string(src), len(packed) < len(src)/3)
	// Output: true true
}

func ExampleAppendCompress() {
	messages := []string{"تم شحن طلبك", "شكرا جزيلا", "إلى اللقاء"}
	buf := make([]byte, 0, 256)
	for _, m := range messages {
		buf = mizan.AppendCompress(buf[:0], []byte(m))
		out, _ := mizan.AppendDecompress(nil, buf)
		fmt.Println(string(out))
	}
	// Output:
	// تم شحن طلبك
	// شكرا جزيلا
	// إلى اللقاء
}

func ExampleInspect() {
	r, err := mizan.Inspect([]byte("والمشاريع"))
	if err != nil {
		panic(err)
	}
	fmt.Println(r.Mode, len(r.Tokens))
	// Output: micro 1
}
