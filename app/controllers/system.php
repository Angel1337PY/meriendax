<?php
if(!$user['is_admin'])throw new HttpError(403,'Solo los administradores pueden ver el estado del sistema.');
$hostApi=getenv('MERIENDAX_HOST_API') ?: '';
$linuxDeployment=getenv('MERIENDAX_DEPLOYMENT')==='linux-fpm';
$activeRelease=getenv('MERIENDAX_ACTIVE_RELEASE') ?: 'desarrollo';
if($linuxDeployment)$activeRelease=basename(dirname(__DIR__,2));
$stateFile=data_directory().'/updates/active.json';
$updateState=is_file($stateFile) ? json_decode(file_get_contents($stateFile),true,32,JSON_THROW_ON_ERROR) : [];
$activated='—';
if(!empty($updateState['activated_at']))$activated=(new DateTimeImmutable($updateState['activated_at']))->setTimezone(new DateTimeZone('America/Asuncion'))->format('d/m/Y H:i:s');
if($linuxDeployment && is_file(dirname(__DIR__,2).'/meriendax-update.json'))$activated=date('d/m/Y H:i:s',filemtime(dirname(__DIR__,2).'/meriendax-update.json'));
return compact('hostApi','linuxDeployment','activeRelease','updateState','activated');
