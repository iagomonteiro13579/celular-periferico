# Remote Teclado e Mouse

Controle pessoal para Windows x64 pela rede local. Um programa em Go abre o painel de pareamento no computador e entrega a interface do celular pelo próprio Wi-Fi. Não há serviço externo para operar o PC.

## Uso

1. Em uma rede privada de confiança, abra `RemoteTecladoMouse.exe` como usuário comum e mantenha a janela aberta.
2. Leia o QR do painel pelo celular. O código vale por cinco minutos e dá controle ao primeiro aparelho que o usar. Mantenha-o privado. Confira o endereço e a impressão digital SHA-256 do certificado temporário. Se não conseguir verificar, não prossiga.
3. Use **Touchpad** para escolher a janela. Um toque clica, dois dedos rolam, segurar e mover arrasta.
4. Em **Teclado**, escolha o teclado do celular ou **Teclado completo**. Para Ctrl+Shift+P, toque em Ctrl, Shift e P, nessa ordem. As teclas são liberadas ao fim da combinação.
5. Use **Encerrar sessão** no painel ou feche o console do programa. Para outra sessão, abra o executável de novo.

Se a conexão falhar, verifique o perfil da rede, o isolamento entre clientes e a permissão do aplicativo no firewall. Mantenha o firewall ativo. Não exponha a porta na internet. O certificado autoassinado pode ser recusado por alguns navegadores. Não use este protótipo para digitar segredos. Ele atua na janela em foco e pode não funcionar em aplicativos elevados ou jogos que exigem entrada física.

## Arquivos

- Abra [Guia.html](Guia.html) localmente para explorar a arquitetura.
- Abra [Simulador.html](Simulador.html) como arquivo local para testar a interface sem controlar o PC.
- O [painel de pareamento](Fonte/web/panel.html) e o [controle para celular](Fonte/web/phone.html) são incorporados ao executável. Use o QR gerado ao executar o programa.
- O [código-fonte](Fonte) inclui os testes e as [licenças](Fonte/LICENSES.txt).

## Compilação no PowerShell

Com Go 1.27.5 para Windows x64 instalado, na raiz do projeto, execute

```powershell
Set-Location Fonte
go mod download
go mod verify
go test ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o ..\RemoteTecladoMouse.exe .
```

O painel do computador usa uma porta local dinâmica. O controle do celular se conecta por HTTPS e WSS ao IPv4 privado do PC na porta TCP 47831. O QR e o certificado são criados em memória a cada inicialização.
