package socks5

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"sublink/models"
)

func BenchmarkGatewayHealthRanking(b *testing.B) {
	for _, size := range []int{1000, 10000, 20000} {
		nodes := make([]models.Node, size)
		for i := range nodes {
			link := fmt.Sprintf("trojan://fixture@edge-%d.example.test:443#Edge", i)
			digest := sha256.Sum256([]byte(link))
			nodes[i] = models.Node{ID: i + 1, Link: link, LinkHash: hex.EncodeToString(digest[:])}
		}
		for _, observed := range []int{1, size} {
			b.Run(fmt.Sprintf("size=%d/observed=%d", size, observed), func(b *testing.B) {
				health := newNodeHealth()
				for _, node := range nodes[:observed] {
					health.recordProbeSuccess(node, 25)
				}
				b.ReportAllocs()
				for b.Loop() {
					if len(health.rank(nodes, false)) != len(nodes) {
						b.Fatal("ranking changed the candidate count")
					}
				}
			})
		}
	}
}
