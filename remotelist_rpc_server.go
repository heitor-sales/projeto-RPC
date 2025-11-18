package main

import (
	"fmt"
	remotelist "ifpb/remotelist/pkg" // O pacote com a lógica
	"log"                            // Para logs do servidor
	"net"
	"net/rpc"
	"time" // Para o 'Sleep' da goroutine de snapshot
)

const (
	logPath          = "operacoes.log"  // Caminho do arquivo de log
	snapshotPath     = "snapshot.dat"   // Caminho do arquivo de snapshot
	snapshotInterval = 30 * time.Second // Intervalo para salvar (30 segundos)
)

func main() {

	// 1. Cria a instância, passando os caminhos dos arquivos
	list := remotelist.NewRemoteList(logPath, snapshotPath)

	// 2. Chama o novo método para carregar o estado (Snapshot + Log)
	// Isso acontece antes de aceitar conexões
	list.LoadState()

	// 3. Adiciona um 'defer' para fechar o arquivo de log quando o servidor parar
	defer list.Close()

	// 4. Registra o serviço RPC (como antes)
	rpcs := rpc.NewServer()
	rpcs.Register(list)

	//
	// 'go' inicia esta função em uma "thread" separada (goroutine)
	// Ela rodará em paralelo com o servidor principal
	go func() {
		for {
			// 1. "Dorme" pelo intervalo definido (30 segundos)
			time.Sleep(snapshotInterval)

			// 2. Acorda e salva o snapshot
			log.Println("BACKGROUND: Iniciando salvamento do snapshot...")
			if err := list.SaveSnapshot(); err != nil {
				log.Printf("BACKGROUND: Erro ao salvar snapshot: %v", err)
			} else {
				log.Println("BACKGROUND: Snapshot salvo com sucesso.")
			}
		}
	}() // O '()' no final executa a função anônima

	// --- LOOP DO SERVIDOR ---
	l, e := net.Listen("tcp", "[localhost]:5000")
	if e != nil {
		fmt.Println("listen error:", e)
	}
	defer l.Close()

	log.Println("Servidor RPC ouvindo na porta :5000")

	for {
		conn, err := l.Accept()
		if err == nil {
			go rpcs.ServeConn(conn) // Atende o cliente
		} else {
			break
		}
	}
}
