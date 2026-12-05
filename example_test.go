package swissecho_test

import (
	"fmt"

	swissecho "github.com/tekkenking/swissecho-go"
)

func ExampleNormalize() {
	fmt.Println(swissecho.Normalize("0803 123 4567", "234"))
	fmt.Println(swissecho.Normalize("+44 7911 123456", "234"))
	fmt.Println(swissecho.Normalize("(212) 555-0123", "1"))
	// Output:
	// 2348031234567
	// 447911123456
	// 12125550123
}
