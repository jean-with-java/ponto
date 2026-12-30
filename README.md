# ponto

CLI para calcular o horário de saída do trabalho a partir das marcações de ponto do dia.

## Download

Baixe o arquivo do seu sistema na página [Releases](https://github.com/jean-with-java/ponto/releases/latest):

| Sistema | Arquivo |
|---|---|
| Linux | `ponto_<versão>_linux_amd64.tar.gz` (ou `arm64`) |
| Windows | `ponto_<versão>_windows_amd64.zip` (ou `arm64`) |
| Mac Apple Silicon (M1, M2...) | `ponto_<versão>_darwin_arm64.tar.gz` |
| Mac Intel | `ponto_<versão>_darwin_amd64.tar.gz` |

Extraia e rode o `ponto` pelo terminal. No Mac, o binário não é assinado; libere uma vez com:

```bash
xattr -d com.apple.quarantine ponto
```

No Windows, se o SmartScreen avisar, clique em "Mais informações" e "Executar assim mesmo".

## Instalação via Go

Requer Go instalado:

```bash
go install github.com/jean-with-java/ponto@latest
```

## Uso

Informe as marcações do dia em ordem (entrada, saída, entrada...):

```bash
ponto 07:44 12:43 13:19
```

```
Trabalhado até 13:19 ........ 4h59
Trabalhado até agora ........ 6h48
Intervalo ................... 36min (12:43 - 13:19)
Saída prevista .............. 16:20 (16:10 - 16:30)
Faltam ...................... 1h12  (agora 15:08)
Saldo se sair às 15:08 ...... -1h12
```

Sem argumentos, reaproveita as últimas marcações válidas do dia:

```bash
ponto
```

## Regras

- Jornada de 8h.
- Intervalo mínimo de 30min (apenas informativo).
- A saída prevista mostra entre parênteses a tolerância de 10min para mais ou para menos.
- Com 1 marcação, considera almoço das 12:00 às 12:30.
- Com número par de marcações (em pausa), considera retorno no horário atual.
- Com 2 marcações, informa o horário mínimo de retorno do almoço (30min após a saída).
- `-agora HH:MM` (ou `-saida HH:MM`) simula o horário atual / de saída e mostra o saldo (horas negativas ou extras).
- Parâmetros podem vir em qualquer posição: `ponto 09:39 12:32 13:08 -saida 17:00`.

## Textos da interface

O código é em inglês; os textos exibidos ficam em [`locales/pt-BR.json`](locales/pt-BR.json), embutido no binário na compilação.

## Testes

```bash
go test ./...
```
