package main

import (
	"fmt"
	"net/rpc"
)

// Structs de argumentos
type AppendArgs struct {
	ListId string
	Value  int
}

type GetArgs struct {
	ListId string
	Index  int
}

type ListIdArgs struct {
	ListId string
}

func main() {
	client, err := rpc.Dial("tcp", ":5000")

	// Declara uma variável para receber a resposta booleana (true/false) do método Append
	var reply bool
	// Declara uma variável para receber respostas inteiras (o valor removido, o valor pego, ou o tamanho)
	var reply_i int

	argsAppend := AppendArgs{ListId: "lista A", Value: 10}
	err = client.Call("RemoteList.Append", argsAppend, &reply)

	argsAppend = AppendArgs{ListId: "lista A", Value: 20}
	err = client.Call("RemoteList.Append", argsAppend, &reply)

	argsAppend = AppendArgs{ListId: "lista B", Value: 99} // Em outra lista
	err = client.Call("RemoteList.Append", argsAppend, &reply)

	argsRemove := ListIdArgs{ListId: "lista A"}
	err = client.Call("RemoteList.Remove", argsRemove, &reply_i)
	if err == nil {
		fmt.Println("Elemento retirado da lista A:", reply_i) // Deve ser 20
	}

	argsSize := ListIdArgs{ListId: "lista A"}
	err = client.Call("RemoteList.Size", argsSize, &reply_i)
	if err == nil {
		fmt.Println("Tamanho da lista A:", reply_i) // Deve ser 1
	}

	argsGet := GetArgs{ListId: "lista B", Index: 0}
	err = client.Call("RemoteList.Get", argsGet, &reply_i)
	if err == nil {
		fmt.Println("Elemento 0 da lista B:", reply_i) // Deve ser 99
	}

	argsSize = ListIdArgs{ListId: "lista B"}
	err = client.Call("RemoteList.Size", argsSize, &reply_i)
	if err != nil {
		fmt.Printf("Erro ao chamar Size(listaB): %v\n", err)
	} else {
		fmt.Println("Tamanho da lista B:", reply_i) // Deve ser 1
	}
}
