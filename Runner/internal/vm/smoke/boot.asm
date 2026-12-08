; BIOS boot sector for the nested VM. A serial marker proves guest code ran.
bits 16
org 0x7c00

    xor ax, ax
    mov ds, ax
    cld

    mov dx, 0x3fb           ; COM1 line control
    mov al, 0x80           ; enable divisor latch
    out dx, al
    mov dx, 0x3f8
    mov al, 1              ; 115200 baud
    out dx, al
    inc dx
    xor al, al
    out dx, al
    mov dx, 0x3fb
    mov al, 3              ; 8 data bits, no parity, 1 stop bit
    out dx, al

    mov si, marker
next:
    lodsb
    test al, al
    jz halt
    mov ah, al
wait_transmit:
    mov dx, 0x3fd           ; COM1 line status
    in al, dx
    test al, 0x20
    jz wait_transmit
    mov dx, 0x3f8
    mov al, ah
    out dx, al
    jmp next

halt:
    cli
    hlt
    jmp halt

marker db 'CLASSROOM_NESTED_OK', 13, 10, 0
times 510-($-$$) db 0
dw 0xaa55
