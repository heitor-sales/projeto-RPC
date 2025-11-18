package remotelist

import (
	"bufio"        // Para leitura eficiente de logs
	"encoding/gob" // Para serialização de snapshots
	"errors"
	"fmt"
	"log"     // Para logging de eventos do servidor
	"os"      // Para manipulação de arquivos
	"strconv" // Para conversão de string em log
	"strings" // Para parsing de log
	"sync"    // Para exclusão mútua
)

// RemoteList gerencia um conjunto de listas de inteiros via RPC
// Garante persistência através de um log de operações e snapshots periódicos
// A exclusão mútua é garantida pelo 'mu'
type RemoteList struct {
	mu    sync.Mutex       // Trava para garantir acesso concorrente seguro ao map 'lists' e ao 'logFile'
	lists map[string][]int // Estrutura de dados em memória que armazena as listas

	logFile          *os.File // Manipulador do arquivo de log de operações (aberto em modo append)
	snapshotFilePath string   // Caminho para o arquivo de snapshot (usado para salvar e carregar)
}

// Define os argumentos para a chamada RPC Append
type AppendArgs struct {
	ListId string // Identificador da lista a ser modificada
	Value  int    // Valor a ser adicionado ao final da lista
}

type GetArgs struct {
	ListId string
	Index  int
}

type ListIdArgs struct {
	ListId string
}

// Inicializa e retorna uma nova instância de RemoteList
// Abre o arquivo de log para escrita (append) e armazena os caminhos
// Encerra o programa se o arquivo de log não puder ser aberto
func NewRemoteList(logPath, snapshotPath string) *RemoteList {
	// Tenta abrir/criar o arquivo de log em modo de adição (append).
	file, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil { // Se falhar, a persistência não pode ser garantida
		log.Fatalf("Erro ao abrir arquivo de log: %v", err)
	}

	// Retorna a struct inicializada.
	return &RemoteList{
		lists:            make(map[string][]int), // Inicializa o map
		logFile:          file,                   // Armazena o manipulador do arquivo de log
		snapshotFilePath: snapshotPath,           // Armazena o caminho do snapshot
	}
}

// Carrega o estado do map 'lists' a partir do arquivo de snapshot
// Se o snapshot não existir, retorna nil (iniciando do zero)
func (l *RemoteList) loadFromSnapshot() error {
	file, err := os.Open(l.snapshotFilePath) // Abre o arquivo de snapshot para leitura
	if err != nil {
		if os.IsNotExist(err) {
			log.Println("Arquivo de snapshot não encontrado, iniciando do zero.")
			return nil
		}
		return err // Erro
	}
	defer file.Close() // Garante que o arquivo seja fechado ao final da função

	log.Println("Carregando estado do snapshot...")
	decoder := gob.NewDecoder(file) // Cria um decodificador GOB
	// Decodifica o arquivo diretamente no map 'lists' (passado por referência)
	return decoder.Decode(&l.lists)
}

// Aplica as operações do arquivo de log para reconstruir o estado em memória
// Esta função é chamada antes do servidor aceitar conexões, por isso não requer lock
func (l *RemoteList) loadFromLog() error {
	l.logFile.Close() // Fecha o arquivo (aberto para append) para reabri-lo para leitura

	file, err := os.Open(l.logFile.Name()) // Abre o log (pelo nome) para leitura
	if err != nil {
		if os.IsNotExist(err) {
			log.Println("Arquivo de log não encontrado.")
			return nil
		}
		return err
	}
	defer file.Close() // Garante o fechamento do arquivo de leitura

	log.Println("Aplicando operações do log...")
	scanner := bufio.NewScanner(file) // Cria um leitor de arquivo linha por linha
	for scanner.Scan() {              // Itera sobre cada linha do arquivo de log
		line := scanner.Text()            // Obtém a linha atual como string
		parts := strings.Split(line, ",") // Divide a linha em partes (ex: "APPEND", "lista A", "10")
		if len(parts) < 2 {
			continue // Pula linhas mal formatadas
		}

		op := parts[0]     // Primeira parte é a operação
		listId := parts[1] // Segunda parte é o ID da lista

		// Reconstrói o estado em memória (sem lock, pois é a inicialização)
		switch op {
		case "APPEND":
			if len(parts) == 3 {
				value, _ := strconv.Atoi(parts[2])               // Converte o valor de string para int
				l.lists[listId] = append(l.lists[listId], value) // Executa o append
			}
		case "REMOVE":
			list := l.lists[listId] // Obtém a lista
			if len(list) > 0 {      // Verifica se não está vazia
				l.lists[listId] = list[:len(list)-1] // Executa a remoção
			}
		}
	}

	// Reabre o arquivo de log em modo append para novas operações
	l.logFile, err = os.OpenFile(l.logFile.Name(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatalf("Erro fatal ao reabrir arquivo de log: %v", err)
	}
	return scanner.Err() // Retorna qualquer erro ocorrido durante o Scan()
}

// Recuperação do estado, carregando o snapshot e depois aplicando o log
// Deve ser chamado pelo servidor na inicialização, antes de aceitar conexões
func (l *RemoteList) LoadState() {
	// 1. Tenta carregar o snapshot (estado base)
	if err := l.loadFromSnapshot(); err != nil {
		log.Printf("Erro ao carregar snapshot: %v", err)
	}
	// 2. Tenta aplicar o log (operações recentes)
	if err := l.loadFromLog(); err != nil {
		log.Printf("Erro ao carregar log: %v", err)
	}
	log.Println("Estado carregado. Listas prontas.")
}

// Salva o estado atual do map 'lists' em um arquivo e trunca o log
// Esta operação adquire o lock, pausando outras operações para garantir consistência
func (l *RemoteList) SaveSnapshot() error {
	l.mu.Lock()         // Adquire o lock, pausando todas as outras operações (Append/Remove)
	defer l.mu.Unlock() // Garante que o lock seja liberado ao final da função

	file, err := os.Create(l.snapshotFilePath) // Cria/sobrescreve o arquivo de snapshot
	if err != nil {
		return err
	}
	defer file.Close() // Garante o fechamento do arquivo de snapshot

	encoder := gob.NewEncoder(file) // Cria um codificador GOB
	// Serializa o map 'lists' inteiro para o arquivo
	if err := encoder.Encode(l.lists); err != nil {
		return err
	}

	// Se o snapshot foi salvo, zera o log de operações
	l.logFile.Close()                                        // Fecha o manipulador de arquivo atual
	if err := os.Truncate(l.logFile.Name(), 0); err != nil { // Zera o arquivo de log
		return err
	}

	// Reabre o arquivo de log (vazio) para futuras operações
	l.logFile, err = os.OpenFile(l.logFile.Name(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	return err
}

// Fecha o manipulador de arquivo de log
// Deve ser chamado via 'defer' no servidor
func (l *RemoteList) Close() {
	l.logFile.Close() // Fecha o arquivo de log de forma limpa.
}

// --- MÉTODOS RPC ---

// Adiciona um valor a uma lista, persistindo a operação no log
func (l *RemoteList) Append(args AppendArgs, reply *bool) error {
	l.mu.Lock()         // Adquire o lock
	defer l.mu.Unlock() // Libera o lock no final

	// 1. Persistência: Escreve no log antes de alterar a memória
	_, err := fmt.Fprintf(l.logFile, "APPEND,%s,%d\n", args.ListId, args.Value)
	if err != nil {
		return err // Falha ao escrever no log, aborta a operação
	}

	// 2. Atualização em Memória
	list := l.lists[args.ListId]    // Obtém a lista ou 'nil' se for nova
	list = append(list, args.Value) // Adiciona o valor à fatia
	l.lists[args.ListId] = list     // Salva a fatia de volta no map

	fmt.Printf("Append na lista '%s': %v\n", args.ListId, l.lists[args.ListId])
	*reply = true // Define a resposta de sucesso para o cliente
	return nil    // Retorna 'nil' (nenhum erro)
}

// Remove o último valor de uma lista, persistindo a operação no log
func (l *RemoteList) Remove(args ListIdArgs, reply *int) error {
	l.mu.Lock()         // Adquire o lock
	defer l.mu.Unlock() // Libera o lock no final

	// Valida se a lista existe e não está vazia
	list, ok := l.lists[args.ListId]
	if !ok || len(list) == 0 {
		return errors.New("lista não encontrada ou está vazia")
	}

	// 1. Persistência
	_, err := fmt.Fprintf(l.logFile, "REMOVE,%s\n", args.ListId)
	if err != nil {
		return err // Falha ao escrever no log, aborta
	}

	// 2. Atualização em Memória
	lastIndex := len(list) - 1              // Calcula o índice do último elemento
	*reply = list[lastIndex]                // Armazena o valor removido na resposta do cliente
	l.lists[args.ListId] = list[:lastIndex] // Reatribui a fatia sem o último elemento

	fmt.Printf("Remove da lista '%s': %v\n", args.ListId, l.lists[args.ListId])
	return nil // Retorna 'nil' (nenhum erro)
}

// Retorna um valor de um índice específico. Operação de leitura, não gera log
func (l *RemoteList) Get(args GetArgs, reply *int) error {
	l.mu.Lock()         // Adquire o lock (necessário para leitura segura durante snapshots)
	defer l.mu.Unlock() // Libera o lock no final

	list, ok := l.lists[args.ListId] // Obtém a lista
	if !ok {
		return errors.New("lista não encontrada")
	}
	// Valida os limites do índice
	if args.Index < 0 || args.Index >= len(list) {
		return errors.New("índice fora dos limites")
	}

	*reply = list[args.Index] // Armazena o valor solicitado na resposta
	return nil                // Retorna 'nil' (nenhum erro)
}

// Size retorna o tamanho de uma lista. Operação de leitura, não gera log
func (l *RemoteList) Size(args ListIdArgs, reply *int) error {
	l.mu.Lock()         // Adquire o lock (necessário para leitura segura)
	defer l.mu.Unlock() // Libera o lock no final

	list, ok := l.lists[args.ListId] // Obtém a lista
	if !ok {
		*reply = 0 // Define o tamanho como 0 se a lista não for encontrada
		return errors.New("lista não encontrada")
	}

	*reply = len(list) // Armazena o tamanho (número de elementos) na resposta
	return nil
}
