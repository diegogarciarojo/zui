# Política de seguridad

## Reportar una vulnerabilidad

No abras un issue público para algo que creas explotable (saltarse la
autenticación, ejecución remota de código, inyección, exposición de tokens de
Z-LK o de credenciales, escalada de privilegios). Usa el reporte privado de
GitHub: pestaña **Security** del repositorio → **Report a vulnerability**.
Incluye la versión de Z-UI, los pasos para reproducirlo y el impacto.

## Recomendaciones de despliegue

- Z-UI controla todos tus proxies: ponlo detrás de HTTPS (opción SSL del menú
  `z-ui`) y usa una ruta web aleatoria, usuario y contraseña fuertes y 2FA.
- Los tokens de vinculación (`.zLK zenlace <token>`) dan acceso de
  vinculación mientras sean válidos: genera tokens de vida corta y revócalos al
  terminar.
- Un proxy desvinculado desde el panel deja de aceptar órdenes de Z-UI.

## Versiones soportadas

Solo la última versión recibe correcciones de seguridad.
