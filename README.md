# Celular Periférico

Use seu celular como teclado e touchpad do Windows x64 na mesma rede Wi-Fi. O controle funciona pelo aplicativo Android ou pelo navegador. O aplicativo e o atalho já instalados continuam com o nome **Remote Teclado e Mouse**.

## Downloads

| Dispositivo | Arquivo |
| --- | --- |
| Android 9 ou superior | [Aplicativo 2.1.1 (APK)](https://github.com/iagomonteiro13579/celular-periferico/releases/download/v2.1.1/Remote-Teclado-e-Mouse-2.1.1.apk) |
| Windows x64 | [Receptor 2.1.2 com modo administrador (ZIP)](https://github.com/iagomonteiro13579/celular-periferico/releases/download/v2.1.2/Celular-Periferico-Windows-x64.zip) |

Se o celular já está pareado, abra **Remote Teclado e Mouse** no PC e depois no celular. O aplicativo se reconecta automaticamente. Para a primeira conexão, siga os passos abaixo.

## Janelas executadas como administrador

Para uso diário, execute `CelularPeriferico.exe` normalmente. O atalho anterior **Remote Teclado e Mouse** também funciona no modo comum. O mesmo APK 2.1.1 atende aos dois modos.

1. Pareie o APK uma vez no modo comum. Mantenha o painel aberto se precisar do celular para operar o PC.
2. No PC, use o atalho **Celular Periférico - Administrador** ou clique com o botão direito em `CelularPeriferico.exe` e escolha **Executar como administrador**. Confirme a solicitação do Windows no próprio computador, com a mesma conta do pareamento.
3. Se o receptor comum já estiver em uso, clique em **Encerrar sessão** no painel dele em até dois minutos. A janela do modo administrador aguarda a liberação da porta. Mantenha o APK aberto para reconectar.
4. Quando terminar, feche a janela do modo administrador. Para voltar ao modo comum, abra o atalho normal.

Nesse modo, o celular pode enviar cliques e teclas a programas com privilégios de administrador. Use apenas na sua rede de confiança. Só o APK já cadastrado pode se conectar. O receptor não abre o painel nem aceita novos pareamentos e encerra após 15 minutos sem comandos. Se o IP tiver mudado, abra primeiro o modo comum para renovar o certificado.

O Windows limita o [SendInput](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendinput) ao nível de permissão do receptor ou abaixo dele. A [confirmação do UAC](https://learn.microsoft.com/en-us/windows/security/application-security/application-control/user-account-control/how-it-works) na área de trabalho segura exige interação local. O controle também não atua na tela de bloqueio.

## Android • versão 2.1.1

Para atualizar o app 2.1.0, instale o APK por cima e toque em **Atualizar**. Mantenha os dados do aplicativo e o receptor 2.1 do PC. O pareamento continua salvo.

O touchpad envia o primeiro movimento reconhecido sem esperar outro quadro e usa TCP_NODELAY. No Android 10 ou mais recente, o app solicita Wi-Fi de baixa latência enquanto está conectado em primeiro plano. Isso pode aumentar o consumo de bateria durante o uso. Depois de alguns segundos, toque em **Conectado** para ver o tempo de ida e volta das mensagens até o receptor. A medição é atualizada a cada três segundos e não inclui o tempo de exibição do cursor.

1. Abra o receptor atualizado no Windows e instale Remote-Teclado-e-Mouse-2.1.1.apk no Android 9 ou posterior. Use uma rede privada de confiança.
2. No painel do PC, clique em **Parear APK**. Abra o app e toque em **Ler QR do PC**. A câmera é usada apenas para esse código. O QR dura cinco minutos. Não o compartilhe.
3. Feche a aba de controle no celular se ela estiver ativa. O app e o navegador podem ficar cadastrados ao mesmo tempo, com uma conexão ativa por vez. Para revogar, use **Esquecer APK** ou **Esquecer navegador** no painel.
4. Depois, abra o app no mesmo Wi-Fi. A conexão é suspensa em segundo plano e retomada ao voltar. Deixe o receptor aberto. Ao mudar de rede no PC, reabra o receptor para ele selecionar o novo endereço.

O app tenta o último IP e escuta anúncios locais em UDP 47832 enquanto estiver aberto. A descoberta não autoriza o acesso. O app verifica a chave pública do certificado TLS cadastrada no QR, além do IP no certificado, e o PC verifica a assinatura de um desafio. O WebView só carrega os arquivos empacotados. O servidor mantém sua chave TLS ao mudar de IP. Se o roteador bloquear anúncios, informe o endereço do painel em **Usar outro endereço IP**. Não há Firebase, nuvem de comandos ou controle fora da rede local.

### Gestos e texto

- **Pinça** sobre o touchpad envia Ctrl + roda do mouse. Separe os dedos para ampliar, aproxime para reduzir. O resultado depende do aplicativo em foco. Dois dedos na mesma direção rolam a página.
- **Teclado → Revisar** abre um rascunho local editável. Selecione ou corrija qualquer trecho, depois toque em **Enviar ao PC**. A frase vai para a janela ativa, sem Enter adicional. As quebras de linha que você incluiu são enviadas como Enter. Restaure a última cópia com **Restaurar**. O rascunho é temporário e não sobrevive ao encerramento do app.
- **Ao vivo** envia durante a digitação. Para alterações extensas prefira o rascunho, pois o campo não lê o conteúdo da janela do PC.
- **Completo** dá acesso às seis abas de teclas físicas e modificadores.

### Compilar o Android

No PowerShell 7 do Windows, execute o script [Android/build.ps1](Android/build.ps1) com JDK 21, SDK Android 36.1 e build-tools 36.0.0. O script baixa dependências Maven com hashes SHA-256 verificados. Mantém a chave privada de assinatura e a senha protegida pela DPAPI em %LOCALAPPDATA%\RemoteTecladoMouse\AndroidSigning. Preserve esse diretório e o perfil do Windows para assinar atualizações. Nenhuma chave privada está no repositório. Veja [as licenças](Android/NOTICE.txt).

## Uso pelo navegador

1. Em uma rede privada de confiança, abra `CelularPeriferico.exe` como usuário comum e mantenha a janela aberta.
2. Leia o QR do painel em uma aba normal do Chrome. Salve a página nos favoritos após conectar. O código vale por cinco minutos e dá controle ao primeiro aparelho que o usar. Mantenha-o privado. Confira o endereço e a impressão digital SHA-256 do certificado local. Se não conseguir verificar, não prossiga.
3. Use **Touchpad** para escolher a janela. Um toque clica, dois dedos rolam, segurar e mover arrasta.
4. Em **Teclado**, escolha o teclado do celular ou **Completo**. Para Ctrl+Shift+P, toque em Ctrl, Shift e P, nessa ordem. As teclas são liberadas ao fim da combinação.
5. Use **Encerrar sessão** no painel ou feche o console do programa. Para outra sessão, abra o executável de novo e use o favorito no mesmo navegador. O pareamento é mantido.

## Pareamento e teclado

O receptor aceita uma aba de controle por vez e não encerra por inatividade. A chave privada do celular fica no IndexedDB do navegador. O PC mantém a chave pública e o certificado local com proteção DPAPI do usuário do Windows. O QR de primeiro uso muda a cada cinco minutos até parear. Se perder o celular, use **Esquecer navegador** no painel do PC. Repita o pareamento se mudar o endereço do PC, apagar os dados do site ou trocar de navegador.

Se a rede cair ou o Android suspender a aba, volte à página para retomar a conexão. Ao reiniciar o Windows, abra o atalho para deixar o receptor disponível novamente. O aplicativo não inicia sozinho.

O teclado completo tem as abas ABC, ?123, Fn, Editar, Num e Mídia. Segure as letras da primeira fileira para números ou C para ç. Fn dá acesso a F1–F12, sem simular comandos de firmware específicos de cada notebook. O modo Teclado do celular abre o Gboard original.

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
go build -trimpath -ldflags="-s -w" -o ..\CelularPeriferico.exe .
```

O painel do computador usa uma porta local dinâmica. O controle do celular se conecta por HTTPS e WSS ao IPv4 privado do PC na porta TCP 47831. Os códigos de pareamento são temporários. O certificado e a chave TLS ficam protegidos no perfil do Windows.
